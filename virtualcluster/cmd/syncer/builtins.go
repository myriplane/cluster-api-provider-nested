/*
Copyright 2021 The Kubernetes Authors.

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
	_ "github.com/myriplane/cluster-api-provider-nested/virtualcluster/pkg/syncer/resources/configmap"
	_ "github.com/myriplane/cluster-api-provider-nested/virtualcluster/pkg/syncer/resources/endpoints"
	_ "github.com/myriplane/cluster-api-provider-nested/virtualcluster/pkg/syncer/resources/event"
	_ "github.com/myriplane/cluster-api-provider-nested/virtualcluster/pkg/syncer/resources/namespace"
	_ "github.com/myriplane/cluster-api-provider-nested/virtualcluster/pkg/syncer/resources/node"
	_ "github.com/myriplane/cluster-api-provider-nested/virtualcluster/pkg/syncer/resources/persistentvolume"
	_ "github.com/myriplane/cluster-api-provider-nested/virtualcluster/pkg/syncer/resources/persistentvolumeclaim"
	_ "github.com/myriplane/cluster-api-provider-nested/virtualcluster/pkg/syncer/resources/pod"
	_ "github.com/myriplane/cluster-api-provider-nested/virtualcluster/pkg/syncer/resources/secret"
	_ "github.com/myriplane/cluster-api-provider-nested/virtualcluster/pkg/syncer/resources/service"
	_ "github.com/myriplane/cluster-api-provider-nested/virtualcluster/pkg/syncer/resources/serviceaccount"
	_ "github.com/myriplane/cluster-api-provider-nested/virtualcluster/pkg/syncer/resources/storageclass"
)
