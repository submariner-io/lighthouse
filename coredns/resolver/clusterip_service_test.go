/*
SPDX-License-Identifier: Apache-2.0

Copyright Contributors to the Submariner project.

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

package resolver_test

import (
	"context"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"github.com/submariner-io/admiral/pkg/syncer/test"
	"github.com/submariner-io/lighthouse/coredns/resolver"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	k8snet "k8s.io/utils/net"
	mcsv1b1 "sigs.k8s.io/mcs-api/pkg/apis/v1beta1"
)

var _ = Describe("GetDNSRecords", func() {
	Describe("ClusterIP Service", func() {
		When("a service is present in one cluster", testClusterIPServiceInOneCluster)
		When("a service is present in two clusters", testClusterIPServiceInTwoClusters)
		When("a service is present in three clusters", testClusterIPServiceInThreeClusters)
		Context("with a clusterset IP", testClusterSetIP)

		testClusterIPServiceMisc()
	})
})

func testClusterIPServiceInOneCluster() {
	t := newTestDriver()

	expDNSRecord := resolver.DNSRecord{
		IP:          serviceIP1,
		Ports:       []mcsv1b1.ServicePort{port1},
		ClusterName: clusterID1,
	}

	BeforeEach(func(ctx context.Context) {
		t.resolver.PutServiceImport(newAggregatedServiceImport(namespace1, service1))

		t.putEndpointSlice(ctx, newClusterIPEndpointSlice(namespace1, service1, expDNSRecord.ClusterName, expDNSRecord.IP,
			true, expDNSRecord.Ports...))
	})

	Context("and no specific cluster is requested", func() {
		It("should consistently return its DNS record", func() {
			for range 5 {
				t.assertDNSRecordsFound(namespace1, service1, "", "", k8snet.IPv4, false, expDNSRecord)
			}
		})
	})

	Context("and the cluster is requested", func() {
		It("should consistently return its DNS record", func() {
			for range 5 {
				t.assertDNSRecordsFound(namespace1, service1, clusterID1, "", k8snet.IPv4, false, expDNSRecord)
			}
		})
	})

	Context("and it becomes disconnected", func() {
		BeforeEach(func() {
			t.clusterStatus.DisconnectAll(k8snet.IPv4)
		})

		It("should return no DNS records", func() {
			t.assertDNSRecordsFound(namespace1, service1, "", "", k8snet.IPv4, false)
		})

		Context("and the cluster is requested", func() {
			It("should still return its DNS record", func() {
				t.assertDNSRecordsFound(namespace1, service1, clusterID1, "", k8snet.IPv4, false, expDNSRecord)
			})
		})
	})

	Context("and it becomes unhealthy", func() {
		BeforeEach(func(ctx context.Context) {
			t.putEndpointSlice(ctx, newClusterIPEndpointSlice(namespace1, service1, clusterID1, serviceIP1, false, expDNSRecord.Ports...))
		})

		It("should return no DNS records", func() {
			t.assertDNSRecordsFound(namespace1, service1, "", "", k8snet.IPv4, false)
		})

		Context("and the cluster is requested", func() {
			It("should still return its DNS record", func() {
				t.assertDNSRecordsFound(namespace1, service1, clusterID1, "", k8snet.IPv4, false, expDNSRecord)
			})
		})
	})

	Context("and the service information is updated", func() {
		BeforeEach(func(ctx context.Context) {
			t.putEndpointSlice(ctx, newClusterIPEndpointSlice(namespace1, service1, clusterID1, serviceIP2, true, port2))
		})

		It("should return the correct DNS record information", func() {
			t.assertDNSRecordsFound(namespace1, service1, "", "", k8snet.IPv4, false, resolver.DNSRecord{
				IP:          serviceIP2,
				Ports:       []mcsv1b1.ServicePort{port2},
				ClusterName: clusterID1,
			})
		})
	})

	Context("and a non-existent cluster is specified", func() {
		It("should return no DNS records found", func() {
			t.assertDNSRecordsNotFound(namespace1, service1, "non-existent", "")
		})
	})
}

func testClusterIPServiceInTwoClusters() {
	t := newTestDriver()

	JustBeforeEach(func(ctx context.Context) {
		t.resolver.PutServiceImport(newAggregatedServiceImport(namespace1, service1))

		t.putEndpointSlice(ctx, newClusterIPEndpointSlice(namespace1, service1, clusterID1, serviceIP1, true, port1))
		t.putEndpointSlice(ctx, newClusterIPEndpointSlice(namespace1, service1, clusterID2, serviceIP2, true, port1))
	})

	Context("and no specific cluster is requested", func() {
		It("should consistently return the DNS records round-robin", func() {
			t.testRoundRobin(namespace1, service1, serviceIP1, serviceIP2)
		})
	})

	Context("and one is the local cluster", func() {
		BeforeEach(func() {
			t.clusterStatus.SetLocalClusterID(clusterID1)
		})

		It("should consistently return its DNS record", func() {
			for range 10 {
				Expect(t.getNonHeadlessDNSRecord(namespace1, service1, "").IP).To(Equal(serviceIP1))
			}
		})
	})

	Context("and one becomes disconnected", func() {
		expDNSRecord := resolver.DNSRecord{
			IP:          serviceIP2,
			Ports:       []mcsv1b1.ServicePort{port1},
			ClusterName: clusterID2,
		}

		BeforeEach(func() {
			t.clusterStatus.DisconnectClusterID(clusterID1, k8snet.IPv4)
		})

		Context("and no specific cluster is requested", func() {
			It("should consistently return the DNS record of the connected cluster", func() {
				for range 10 {
					t.assertDNSRecordsFound(namespace1, service1, "", "", k8snet.IPv4, false, expDNSRecord)
				}
			})
		})

		Context("and the disconnected cluster is requested", func() {
			It("should still return its DNS record", func() {
				t.assertDNSRecordsFound(namespace1, service1, clusterID1, "", k8snet.IPv4, false, resolver.DNSRecord{
					IP:          serviceIP1,
					Ports:       []mcsv1b1.ServicePort{port1},
					ClusterName: clusterID1,
				})
			})
		})

		Context("and the connected cluster is requested", func() {
			It("should return its DNS record", func() {
				t.assertDNSRecordsFound(namespace1, service1, clusterID2, "", k8snet.IPv4, false, expDNSRecord)
			})
		})
	})

	Context("and both become disconnected", func() {
		BeforeEach(func() {
			t.clusterStatus.DisconnectAll(k8snet.IPv4)
		})

		It("should return no DNS records", func() {
			t.assertDNSRecordsFound(namespace1, service1, "", "", k8snet.IPv4, false)
		})
	})

	Context("and one becomes unhealthy", func() {
		expDNSRecord := resolver.DNSRecord{
			IP:          serviceIP1,
			Ports:       []mcsv1b1.ServicePort{port1},
			ClusterName: clusterID1,
		}

		JustBeforeEach(func(ctx context.Context) {
			t.putEndpointSlice(ctx, newClusterIPEndpointSlice(namespace1, service1, clusterID2, serviceIP2, false, port1))
		})

		Context("and no specific cluster is requested", func() {
			It("should consistently return the DNS record of the healthy cluster", func() {
				for range 10 {
					t.assertDNSRecordsFound(namespace1, service1, "", "", k8snet.IPv4, false, expDNSRecord)
				}
			})
		})

		Context("and the unhealthy cluster is requested", func() {
			It("should still return its DNS record", func() {
				t.assertDNSRecordsFound(namespace1, service1, clusterID2, "", k8snet.IPv4, false, resolver.DNSRecord{
					IP:          serviceIP2,
					Ports:       []mcsv1b1.ServicePort{port1},
					ClusterName: clusterID2,
				})
			})
		})

		Context("and the healthy cluster is requested", func() {
			It("should return its DNS record", func() {
				t.assertDNSRecordsFound(namespace1, service1, clusterID1, "", k8snet.IPv4, false, expDNSRecord)
			})
		})
	})

	Context("and one is subsequently removed", func() {
		expDNSRecord := resolver.DNSRecord{
			IP:          serviceIP1,
			Ports:       []mcsv1b1.ServicePort{port1},
			ClusterName: clusterID1,
		}

		JustBeforeEach(func() {
			t.resolver.RemoveEndpointSlice(newClusterIPEndpointSlice(namespace1, service1, clusterID2, serviceIP2, true, port1))
		})

		It("should consistently return the DNS record of the remaining cluster", func() {
			for range 10 {
				t.assertDNSRecordsFound(namespace1, service1, "", "", k8snet.IPv4, false, expDNSRecord)
			}
		})
	})

	Context("and a non-existent local cluster is specified", func() {
		BeforeEach(func() {
			t.clusterStatus.SetLocalClusterID("non-existent")
		})

		It("should consistently return the DNS records round-robin", func() {
			t.testRoundRobin(namespace1, service1, serviceIP1, serviceIP2)
		})
	})
}

func testClusterIPServiceInThreeClusters() {
	t := newTestDriver()

	BeforeEach(func(ctx context.Context) {
		t.resolver.PutServiceImport(newAggregatedServiceImport(namespace1, service1))

		t.putEndpointSlice(ctx, newClusterIPEndpointSlice(namespace1, service1, clusterID1, serviceIP1, true, port1))
		t.putEndpointSlice(ctx, newClusterIPEndpointSlice(namespace1, service1, clusterID2, serviceIP2, true, port1, port2))
		t.putEndpointSlice(ctx, newClusterIPEndpointSlice(namespace1, service1, clusterID3, serviceIP3, true, port1))
	})

	Context("and no specific cluster is requested", func() {
		It("should consistently return the DNS records round-robin", func() {
			t.testRoundRobin(namespace1, service1, serviceIP1, serviceIP2, serviceIP3)
		})

		It("should consistently return the merged service ports", func() {
			for range 10 {
				Expect(t.getNonHeadlessDNSRecord(namespace1, service1, "").Ports).To(Equal([]mcsv1b1.ServicePort{port1}))
			}
		})
	})

	Context("and a specific cluster is requested", func() {
		expDNSRecord := resolver.DNSRecord{
			IP:          serviceIP2,
			Ports:       []mcsv1b1.ServicePort{port1, port2},
			ClusterName: clusterID2,
		}

		It("should consistently return its DNS record", func() {
			for range 10 {
				t.assertDNSRecordsFound(namespace1, service1, clusterID2, "", k8snet.IPv4, false, expDNSRecord)
			}
		})
	})

	Context("and one becomes disconnected", func() {
		BeforeEach(func() {
			t.clusterStatus.DisconnectClusterID(clusterID3, k8snet.IPv4)
		})

		It("should consistently return the connected clusters' DNS records round-robin", func() {
			t.testRoundRobin(namespace1, service1, serviceIP1, serviceIP2)
		})
	})

	Context("and one becomes unhealthy", func() {
		BeforeEach(func(ctx context.Context) {
			t.putEndpointSlice(ctx, newClusterIPEndpointSlice(namespace1, service1, clusterID2, serviceIP2, false, port1, port2))
		})

		It("should consistently return the healthy clusters' DNS records round-robin", func() {
			t.testRoundRobin(namespace1, service1, serviceIP1, serviceIP3)
		})

		Context("and subsequently healthy again", func() {
			It("should consistently return the all DNS records round-robin", func(ctx context.Context) {
				for range 5 {
					Expect(t.getNonHeadlessDNSRecord(namespace1, service1, "").IP).To(Or(Equal(serviceIP1), Equal(serviceIP3)))
				}

				t.putEndpointSlice(ctx, newClusterIPEndpointSlice(namespace1, service1, clusterID2, serviceIP2, true, port1, port2))

				t.testRoundRobin(namespace1, service1, serviceIP1, serviceIP2, serviceIP3)
			})
		})
	})

	Context("and one becomes disconnected and one becomes unhealthy", func() {
		BeforeEach(func(ctx context.Context) {
			t.clusterStatus.DisconnectClusterID(clusterID2, k8snet.IPv4)
			t.putEndpointSlice(ctx, newClusterIPEndpointSlice(namespace1, service1, clusterID3, serviceIP3, false, port1))
		})

		It("should consistently return the remaining cluster's DNS record round-robin", func() {
			t.testRoundRobin(namespace1, service1, serviceIP1)
		})
	})
}

func testClusterIPServiceMisc() {
	t := newTestDriver()

	When("a service exists in two namespaces", func() {
		BeforeEach(func(ctx context.Context) {
			t.resolver.PutServiceImport(newAggregatedServiceImport(namespace1, service1))
			t.putEndpointSlice(ctx, newClusterIPEndpointSlice(namespace1, service1, clusterID1, serviceIP1, true))

			t.resolver.PutServiceImport(newAggregatedServiceImport(namespace2, service1))
			t.putEndpointSlice(ctx, newClusterIPEndpointSlice(namespace2, service1, clusterID1, serviceIP2, true))
		})

		It("should return the correct DNS record for each namespace", func() {
			t.assertDNSRecordsFound(namespace1, service1, clusterID1, "", k8snet.IPv4, false, resolver.DNSRecord{
				IP:          serviceIP1,
				Ports:       []mcsv1b1.ServicePort{},
				ClusterName: clusterID1,
			})

			t.assertDNSRecordsFound(namespace2, service1, clusterID1, "", k8snet.IPv4, false, resolver.DNSRecord{
				IP:          serviceIP2,
				Ports:       []mcsv1b1.ServicePort{},
				ClusterName: clusterID1,
			})
		})
	})

	When("a cluster's EndpointSlice is initially created before the ServiceImport", func() {
		It("should eventually process them and return its DNS record", func(ctx context.Context) {
			es := newClusterIPEndpointSlice(namespace1, service1, clusterID1, serviceIP1, true)
			Expect(t.resolver.PutEndpointSlices(ctx, es)).To(BeTrue())

			t.awaitDNSRecords(namespace1, service1, clusterID1, "", false)

			t.resolver.PutServiceImport(newAggregatedServiceImport(namespace1, service1))
			t.putEndpointSlice(ctx, es)

			t.assertDNSRecordsFound(namespace1, service1, "", "", k8snet.IPv4, false, resolver.DNSRecord{
				IP:          serviceIP1,
				Ports:       []mcsv1b1.ServicePort{},
				ClusterName: clusterID1,
			})
		})
	})

	When("a local cluster ServiceImport is created", func() {
		It("should ignore it", func(ctx context.Context) {
			serviceImport := &mcsv1b1.ServiceImport{
				ObjectMeta: metav1.ObjectMeta{
					Name:      service1 + "-" + namespace1 + "-" + clusterID1,
					Namespace: submarinerNamespace,
					Labels: map[string]string{
						mcsv1b1.LabelServiceName: service1,
					},
				},
				Spec: mcsv1b1.ServiceImportSpec{
					Type: mcsv1b1.ClusterSetIP,
					IPs:  []string{serviceIP1},
				},
				Status: mcsv1b1.ServiceImportStatus{
					Clusters: []mcsv1b1.ClusterStatus{
						{
							Cluster: clusterID1,
						},
					},
				},
			}

			t.resolver.PutServiceImport(serviceImport)

			Expect(t.resolver.PutEndpointSlices(ctx, newClusterIPEndpointSlice(namespace1, service1, clusterID1, serviceIP1, true))).To(BeTrue())

			t.resolver.RemoveServiceImport(serviceImport)
		})
	})

	When("an aggregated ServiceImport on the broker is created", func() {
		It("should ignore it", func(ctx context.Context) {
			serviceImport := &mcsv1b1.ServiceImport{
				ObjectMeta: metav1.ObjectMeta{
					Name:      service1 + "-" + namespace1,
					Namespace: test.RemoteNamespace,
					Annotations: map[string]string{
						mcsv1b1.LabelServiceName: service1,
					},
				},
				Spec: mcsv1b1.ServiceImportSpec{
					Type: mcsv1b1.ClusterSetIP,
				},
			}

			t.resolver.PutServiceImport(serviceImport)

			Expect(t.resolver.PutEndpointSlices(ctx, newClusterIPEndpointSlice(namespace1, service1, clusterID1, serviceIP1, true))).To(BeTrue())

			t.resolver.RemoveServiceImport(serviceImport)
		})
	})
}

func testClusterSetIP() {
	t := newTestDriver()

	var clusterSetIP string

	BeforeEach(func(ctx context.Context) {
		clusterSetIP = "243.1.0.1"
	})

	JustBeforeEach(func(ctx context.Context) {
		si := newAggregatedServiceImport(namespace1, service1)

		si.Spec.IPs = []string{clusterSetIP}
		t.resolver.PutServiceImport(si)

		// We call PutServiceImport separately with the ports to ensure it updates the cache. This simulates the
		// real behavior where the port information is added/updated in the ServiceImport some time after creation.
		si.Spec.Ports = []mcsv1b1.ServicePort{port1, port2}
		t.resolver.PutServiceImport(si)

		t.putEndpointSlice(ctx, newClusterIPEndpointSlice(namespace1, service1, clusterID1, serviceIP1, true, port1))
		t.putEndpointSlice(ctx, newClusterIPEndpointSlice(namespace1, service1, clusterID2, serviceIP2, true, port2))
	})

	Context("and no specific cluster is requested", func() {
		It("should return the clusterset IP DNS record", func() {
			t.assertDNSRecordsFound(namespace1, service1, "", "", k8snet.IPv4, false, resolver.DNSRecord{
				IP:    clusterSetIP,
				Ports: []mcsv1b1.ServicePort{port1, port2},
			})
		})
	})

	Context("and a cluster is requested", func() {
		It("should return its DNS record", func() {
			t.assertDNSRecordsFound(namespace1, service1, clusterID1, "", k8snet.IPv4, false, resolver.DNSRecord{
				IP:          serviceIP1,
				Ports:       []mcsv1b1.ServicePort{port1},
				ClusterName: clusterID1,
			})
		})
	})

	Context("and IPv6 records are requested", func() {
		It("should return no DNS records", func() {
			t.assertDNSRecordsFound(namespace1, service1, "", "", k8snet.IPv6, false)
		})
	})

	Context("and no IP family is specified", func() {
		It("should return the clusterset IP DNS record", func() {
			t.assertDNSRecordsFound(namespace1, service1, "", "", k8snet.IPFamilyUnknown, false, resolver.DNSRecord{
				IP:    clusterSetIP,
				Ports: []mcsv1b1.ServicePort{port1, port2},
			})
		})
	})

	Context("that is IPv6", func() {
		BeforeEach(func(ctx context.Context) {
			clusterSetIP = "fc00:2001::1"
		})

		It("should return it only for IPv6 records", func() {
			t.assertDNSRecordsFound(namespace1, service1, "", "", k8snet.IPv6, false, resolver.DNSRecord{
				IP:    clusterSetIP,
				Ports: []mcsv1b1.ServicePort{port1, port2},
			})

			t.assertDNSRecordsFound(namespace1, service1, "", "", k8snet.IPv4, false)
		})
	})

	Context("that is invalid", func() {
		BeforeEach(func(ctx context.Context) {
			clusterSetIP = "127.0.0.0"
		})

		It("should return no DNS records found", func() {
			t.assertDNSRecordsNotFound(namespace1, service1, "", "")
		})
	})
}
