# Kubernetes Cluster API Provider Nested

## Overview

Cluster API Provider Nested (CAPN) enables creation and management of nested Kubernetes clusters using the [Cluster API](https://cluster-api.sigs.k8s.io/) framework. The primary component is [VirtualCluster](virtualcluster/), which provides Kubernetes hard multi-tenancy by giving each tenant a dedicated control plane.

For architecture details, quick start guide, and limitations, see [virtualcluster/README.md](virtualcluster/README.md).

## Acknowledgments

This project is a fork of the Kubernetes Authors' [cluster-api-provider-nested](https://github.com/kubernetes-retired/cluster-api-provider-nested).

The core updates and modifications to this fork are based on results obtained from the project, “Research and Development Project of the Enhanced Infrastructures for Post-5G Information and Communication Systems” (JPNP20017), commissioned by the New Energy and Industrial Technology Development Organization (NEDO).

## License

[Apache License 2.0](LICENSE)