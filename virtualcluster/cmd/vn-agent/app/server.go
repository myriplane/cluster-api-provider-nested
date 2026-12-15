/*
Copyright 2019 The Kubernetes Authors.

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

    http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

package app

import (
	"crypto/tls"
	"crypto/x509"
	"fmt"
	"net/http"
	"os"
	"time"

	"k8s.io/apiserver/pkg/server/healthz"

	"github.com/pkg/errors"
	"github.com/spf13/cobra"
	certutil "k8s.io/client-go/util/cert"
	cliflag "k8s.io/component-base/cli/flag"
	"k8s.io/component-base/cli/globalflag"
	"k8s.io/component-base/term"
	"k8s.io/klog/v2"

	"github.com/myriplane/cluster-api-provider-nested/virtualcluster/cmd/vn-agent/app/options"
	utilflag "github.com/myriplane/cluster-api-provider-nested/virtualcluster/pkg/util/flag"
	"github.com/myriplane/cluster-api-provider-nested/virtualcluster/pkg/version/verflag"
	"github.com/myriplane/cluster-api-provider-nested/virtualcluster/pkg/vn-agent/certificate"
	"github.com/myriplane/cluster-api-provider-nested/virtualcluster/pkg/vn-agent/config"
	"github.com/myriplane/cluster-api-provider-nested/virtualcluster/pkg/vn-agent/server"
)

func NewVnAgentCommand(stopChan <-chan struct{}) *cobra.Command {
	s, err := options.NewVnAgentOptions()
	if err != nil {
		klog.Fatalf("unable to initialize command options: %v", err)
	}

	cmd := &cobra.Command{
		Use:  "vn-agent",
		Long: `The vn-agent is proxy between tenant apiserver and kubelet server on physical node.`,
		Run: func(cmd *cobra.Command, args []string) {
			verflag.PrintAndExitIfRequested()
			utilflag.PrintFlags(cmd.Flags())

			c, serverOptions, err := s.Config()
			if err != nil {
				fmt.Fprintf(os.Stderr, "%v\n", err)
				os.Exit(1)
			}

			if err := Run(c, serverOptions, stopChan); err != nil {
				fmt.Fprintf(os.Stderr, "%v\n", err)
				os.Exit(1)
			}
		},
	}

	fs := cmd.Flags()
	namedFlagSets := s.Flags()
	verflag.AddFlags(namedFlagSets.FlagSet("global"))
	globalflag.AddGlobalFlags(namedFlagSets.FlagSet("global"), cmd.Name())

	for _, f := range namedFlagSets.FlagSets {
		fs.AddFlagSet(f)
	}
	usageFmt := "Usage:\n  %s\n"
	cols, _, _ := term.TerminalSize(cmd.OutOrStdout())
	cmd.SetUsageFunc(func(cmd *cobra.Command) error {
		fmt.Fprintf(cmd.OutOrStderr(), usageFmt, cmd.UseLine())
		cliflag.PrintSections(cmd.OutOrStderr(), namedFlagSets, cols)
		return nil
	})
	cmd.SetHelpFunc(func(cmd *cobra.Command, args []string) {
		fmt.Fprintf(cmd.OutOrStdout(), "%s\n\n"+usageFmt, cmd.Long, cmd.UseLine())
		cliflag.PrintSections(cmd.OutOrStdout(), namedFlagSets, cols)
	})

	return cmd
}

// Run start the vn-agent server.
func Run(c *config.Config, serverOption *options.ServerOption, stopCh <-chan struct{}) error {
	handler, err := server.NewServer(c, serverOption)
	if err != nil {
		return errors.Wrapf(err, "create server")
	}

	s := &http.Server{
		Addr:              fmt.Sprintf(":%d", serverOption.Port),
		Handler:           handler,
		ReadHeaderTimeout: time.Minute,
		TLSConfig: &tls.Config{
			ClientAuth: tls.RequestClientCert,
			MinVersion: tls.VersionTLS12,
		},
	}

	if serverOption.ClientCAFile != "" {
		clientCAs, err := certutil.CertsFromFile(serverOption.ClientCAFile)
		if err != nil {
			return errors.Wrapf(err, "unable to load client CA file")
		}

		certPool := x509.NewCertPool()
		for _, cert := range clientCAs {
			certPool.AddCert(cert)
		}

		s.TLSConfig.ClientCAs = certPool
		s.TLSConfig.ClientAuth = tls.RequireAndVerifyClientCert
	}

	tlsConfig, err := certificate.InitializeTLS(serverOption.CertDirectory, serverOption.TLSCertFile, serverOption.TLSPrivateKeyFile, "vn")
	if err != nil {
		return errors.Wrapf(err, "failed to initial tls config")
	}

	klog.Infof("server listen on %s", s.Addr)

	// Buffered for up to three servers; sendListenErr uses non-blocking send so
	// goroutines never block after Run returns.
	errCh := make(chan error, 3)

	go func() {
		if err := s.ListenAndServeTLS(tlsConfig.CertFile, tlsConfig.KeyFile); err != nil && err != http.ErrServerClosed {
			klog.Errorf("tls server exited with error: %v", err)
			sendListenErr(errCh, err)
		}
	}()

	klog.Info("starting health api server on :8080")

	healthMux := http.NewServeMux()
	healthz.InstallHandler(healthMux)
	healthz.InstallLivezHandler(healthMux)
	healthz.InstallReadyzHandler(healthMux)
	healthSrv := &http.Server{
		Addr:              ":8080",
		Handler:           healthMux,
		ReadHeaderTimeout: time.Minute,
	}
	go func() {
		if err := healthSrv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			klog.Errorf("health api server exited with error: %v", err)
			sendListenErr(errCh, err)
		}
	}()

	var metricsSrv *http.Server
	if serverOption.EnableMetrics {
		klog.Infof("starting metrics server on %s", serverOption.MetricsAddr)
		metricsSrv = &http.Server{
			Addr:              serverOption.MetricsAddr,
			Handler:           server.NewMetricsServer(),
			ReadHeaderTimeout: time.Minute,
		}
		go func() {
			if err := metricsSrv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
				klog.Errorf("metrics server exited with error: %v", err)
				sendListenErr(errCh, err)
			}
		}()
	}

	select {
	case <-stopCh:
		klog.Infof("closing server...")
		if err := s.Close(); err != nil {
			klog.Errorf("closing tls server: %v", err)
		}
		if err := healthSrv.Close(); err != nil {
			klog.Errorf("closing health server: %v", err)
		}
		if metricsSrv != nil {
			if err := metricsSrv.Close(); err != nil {
				klog.Errorf("closing metrics server: %v", err)
			}
		}
	case err := <-errCh:
		klog.Errorf("server listen error %v", err)
	}

	return nil
}

// sendListenErr reports a server listen failure without blocking if the error
// has already been handled or the channel is full.
func sendListenErr(errCh chan<- error, err error) {
	select {
	case errCh <- err:
	default:
		klog.Errorf("additional server error (dropped): %v", err)
	}
}
