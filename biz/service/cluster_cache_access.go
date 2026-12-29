package service

import (
	"strings"

	"gorm.io/gorm"

	"github.com/tuxbuddy/kubuddy-service/pkg/authz"
)

// cacheListAccess is derived from the authenticated user, independently of the
// filters in the request. An empty grant set must never mean "all clusters".
type cacheListAccess struct {
	clusters, namespaces []string
}

func listAccessFor(a *authz.Authority, group, resource string) cacheListAccess {
	if a == nil {
		return cacheListAccess{}
	}
	return cacheListAccess{
		clusters:   a.GetAuthorizedClusterIdNamespace(group, resource, false, authz.VerbList),
		namespaces: a.GetAuthorizedClusterIdNamespace(group, resource, true, authz.VerbList),
	}
}

// Match the scope of the stored row. The caller's namespaced flag is a UI hint.
// Apply before LIMIT and COUNT, including when querying deleted objects.
func (a cacheListAccess) apply(tx *gorm.DB) *gorm.DB {
	const clusterRow = "(d.k8s_namespace IS NULL OR d.k8s_namespace = '')"
	const namespaceRow = "d.k8s_namespace <> ''"
	var terms []string
	var args []any
	if containsString(a.clusters, "*") {
		terms = append(terms, clusterRow)
	} else if len(a.clusters) != 0 {
		terms = append(terms, "("+clusterRow+" AND d.cluster_id IN ?)")
		args = append(args, a.clusters)
	}
	if containsString(a.namespaces, "*/*") {
		terms = append(terms, namespaceRow)
	} else {
		var allNamespaces, exact []string
		for _, scope := range a.namespaces {
			clusterID, namespace, ok := strings.Cut(scope, "/")
			// As in Authority.Evaluate, */named is not a grant on every cluster.
			if !ok || clusterID == "" || clusterID == "*" || namespace == "" {
				continue
			}
			if namespace == "*" {
				allNamespaces = append(allNamespaces, clusterID)
			} else {
				exact = append(exact, scope)
			}
		}
		if len(allNamespaces) != 0 {
			terms = append(terms, "("+namespaceRow+" AND d.cluster_id IN ?)")
			args = append(args, allNamespaces)
		}
		if len(exact) != 0 {
			terms = append(terms, "("+namespaceRow+" AND d.cluster_id_and_k8s_namespace IN ?)")
			args = append(args, exact)
		}
	}
	if len(terms) == 0 {
		return tx.Where("1 = 0")
	}
	return tx.Where("("+strings.Join(terms, " OR ")+")", args...)
}
