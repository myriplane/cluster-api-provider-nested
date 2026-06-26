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

package main

import (
	"flag"
	"fmt"
	"os"
	"time"

	_ "k8s.io/client-go/plugin/pkg/client/auth/gcp"
	clusterv1 "sigs.k8s.io/cluster-api/api/v1beta1"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client/config"
	"sigs.k8s.io/controller-runtime/pkg/healthz"
	logf "sigs.k8s.io/controller-runtime/pkg/log"
	"sigs.k8s.io/controller-runtime/pkg/manager"
	metricsserver "sigs.k8s.io/controller-runtime/pkg/metrics/server"
	ctrlwebhook "sigs.k8s.io/controller-runtime/pkg/webhook"

	"github.com/myriplane/cluster-api-provider-nested/virtualcluster/pkg/apis"
	"github.com/myriplane/cluster-api-provider-nested/virtualcluster/pkg/controller"
	vcwebhook "github.com/myriplane/cluster-api-provider-nested/virtualcluster/pkg/webhook"

	cliflag "k8s.io/component-base/cli/flag"

	"github.com/myriplane/cluster-api-provider-nested/virtualcluster/pkg/controller/constants"
	logrutil "github.com/myriplane/cluster-api-provider-nested/virtualcluster/pkg/controller/util/logr"
	debugvc "github.com/myriplane/cluster-api-provider-nested/virtualcluster/pkg/debug"
	"github.com/myriplane/cluster-api-provider-nested/virtualcluster/pkg/syncer/util/featuregate"
	"github.com/myriplane/cluster-api-provider-nested/virtualcluster/pkg/version"
	"github.com/myriplane/cluster-api-provider-nested/virtualcluster/pkg/version/verflag"
)

func main() {
	var (
		logFile                           string
		metricsAddr                       string
		healthAddr                        string
		controlPlaneProvisioner           string
		controlPlaneProvisionerDeprecated string
		leaderElection                    bool
		leaderElectionCmName              string
		leaderElectionID                  string
		leaderElectionResourceLock        string
		maxConcurrentReconciles           int
		versionOpt                        bool
		disableStacktrace                 bool
		enableWebhook                     bool
		provisionerTimeout                time.Duration

		featureGates map[string]bool
	)
	flag.StringVar(&metricsAddr, "metrics-addr", ":0", "The address the metric endpoint binds to.")
	flag.StringVar(&healthAddr, "health-addr", ":8080", "The address of the healthz/readyz endpoint binds to.")
	flag.StringVar(&controlPlaneProvisionerDeprecated, "master-prov", "",
		"DEPRECATED. Use --provisioner flag instead.")
	flag.StringVar(&controlPlaneProvisioner, "provisioner", "native",
		"The underlying platform that will provision control plane for virtualcluster.")
	flag.BoolVar(&leaderElection, "leader-election", true, "If enable leaderelection for vc-manager")
	// Deprecated: the flag used resource type as part of the name. Replaced by leader-elect-resource-name.
	flag.StringVar(&leaderElectionCmName, "le-cm-name", "", "DEPRECATED. Use --leader-elect-resource-name instead")
	flag.StringVar(&leaderElectionID, "leader-elect-resource-name", "vc-manager-leaderelection-lock",
		"The name of the resource that will be used as the resourcelock for leaderelection")
	flag.StringVar(&leaderElectionResourceLock, "leader-elect-resource-lock", "leases",
		"The type of the resource that will be used as the resourcelock for leader election [leases (default), configmaps (deprecated), configmapsleases (deprecated)]")
	flag.IntVar(&maxConcurrentReconciles, "num-reconciles", 10,
		"The max number reconcilers of virtualcluster controller")
	flag.StringVar(&logFile, "log-file", "", "The path of the logfile, if not set, only log to the stderr")
	flag.BoolVar(&versionOpt, "version", false, "Print the version information")
	flag.BoolVar(&disableStacktrace, "disable-stacktrace", false, "If set, the automatic stacktrace is disabled")
	flag.BoolVar(&enableWebhook, "enable-webhook", false, "If set, the virtualcluster webhook is enabled")
	flag.DurationVar(&provisionerTimeout, "provisioner-timeout", 10*time.Minute, "The timeout for provision control-plane statefulsets")

	flag.Var(cliflag.NewMapStringBool(&featureGates), "feature-gates", "A set of key=value pairs that describe featuregate gates for various features.")

	flag.Parse()

	// print version information
	if versionOpt {
		fmt.Printf("VirtualCluster %s\n", verflag.GetVersion(version.Get()))
		os.Exit(0)
	}

	loggr, err := logrutil.NewLogger(logFile, disableStacktrace)
	if err != nil {
		panic(fmt.Sprintf("fail to initialize logr: %s", err))
	}
	logf.SetLogger(loggr)
	log := logf.Log.WithName("entrypoint")

	featuregate.DefaultFeatureGate, err = featuregate.NewFeatureGate(featureGates)
	if err != nil {
		log.Error(err, "unable to set up feature gates")
		os.Exit(1)
	}
	dlog := debugvc.DebugLoggerWithName("main")
	// Get a config to talk to the apiserver
	log.Info("setting up client for manager")
	cfg, err := config.GetConfig()
	if err != nil {
		log.Error(err, "unable to set up client config")
		os.Exit(1)
	}

	// Create a new Cmd to provide shared dependencies and start components
	log.Info("setting up manager")
	dlog.Info("debug on for manager")

	if leaderElectionCmName != "" {
		leaderElectionID = leaderElectionCmName
	}

	// Ensure we use leases instead of deprecated lock types
	if leaderElectionResourceLock == "configmaps" || leaderElectionResourceLock == "configmapsleases" {
		log.Info("ResourceLock is deprecated, migrating to 'leases'", "resourceLock", leaderElectionResourceLock)
		leaderElectionResourceLock = "leases"
	}
	if leaderElectionResourceLock == "" {
		leaderElectionResourceLock = "leases"
	}

	opts := manager.Options{
		LeaderElection:             leaderElection,
		LeaderElectionID:           leaderElectionID,
		LeaderElectionResourceLock: leaderElectionResourceLock,
		HealthProbeBindAddress:     healthAddr,
	}

	// Metrics config in controller-runtime v0.18+ lives under opts.Metrics (instead of the older MetricsBindAddress field).
	// If metricsAddr is set to empty, metrics serving is disabled.
	if metricsAddr != "" {
		opts.Metrics = metricsserver.Options{
			BindAddress: metricsAddr,
		}
	}

	// Only start a webhook server when webhooks are enabled.
	// The webhook server requires TLS cert/key files in CertDir; those are generated by vcwebhook.AddToManager below.
	if enableWebhook {
		opts.WebhookServer = ctrlwebhook.NewServer(ctrlwebhook.Options{
			Port:    constants.VirtualClusterWebhookPort,
			CertDir: constants.VirtualClusterWebhookCertDir,
		})
	}

	mgrOpt := opts
	mgr, err := ctrl.NewManager(cfg, mgrOpt)
	if err != nil {
		log.Error(err, "unable to set up overall controller manager")
		os.Exit(1)
	}

	if err := mgr.AddReadyzCheck("ping", healthz.Ping); err != nil {
		log.Error(err, "unable to create ready check")
		os.Exit(1)
	}
	if err := mgr.AddHealthzCheck("ping", healthz.Ping); err != nil {
		log.Error(err, "unable to create health check")
		os.Exit(1)
	}

	log.Info("Registering Components.")

	// Setup Scheme for all resources
	log.Info("setting up scheme")
	if err := apis.AddToScheme(mgr.GetScheme()); err != nil {
		log.Error(err, "unable add APIs to scheme")
		os.Exit(1)
	}

	if err := clusterv1.AddToScheme(mgr.GetScheme()); err != nil {
		log.Error(err, "unable add APIs to scheme")
		os.Exit(1)
	}

	if controlPlaneProvisionerDeprecated != "" {
		log.Info("The --master-prov flag is deprecated. Use --provisioner instead")
		controlPlaneProvisioner = controlPlaneProvisionerDeprecated
	}

	// Setup all Controllers
	log.Info("Setting up controller")
	ctx := ctrl.SetupSignalHandler()
	if err := (&controller.Controllers{
		Log:                     log.WithName("Controllers"),
		Client:                  mgr.GetClient(),
		ProvisionerName:         controlPlaneProvisioner,
		ProvisionerTimeout:      provisionerTimeout,
		MaxConcurrentReconciles: maxConcurrentReconciles,
	}).SetupWithManager(ctx, mgr); err != nil {
		log.Error(err, "unable to register controllers to the manager")
		os.Exit(1)
	}

	if enableWebhook {
		log.Info("setting up webhooks")
		if err := vcwebhook.AddToManager(mgr, constants.VirtualClusterWebhookCertDir); err != nil {
			log.Error(err, "unable to register webhooks to the manager")
			os.Exit(1)
		}
	}

	// Start the Cmd
	log.Info("Starting the Cmd.")
	if err := mgr.Start(ctx); err != nil {
		log.Error(err, "unable to run the manager")
		os.Exit(1)
	}
}
