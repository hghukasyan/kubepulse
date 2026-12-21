package schedule

import (
	"github.com/kubepulse/kubepulse/pkg/model"
)

func MatchSelector(labels map[string]string, sel *model.LabelSelector) bool {
	if sel == nil {
		return true
	}
	for k, v := range sel.MatchLabels {
		if labels[k] != v {
			return false
		}
	}
	for _, req := range sel.MatchExpressions {
		if !matchExpr(labels, req) {
			return false
		}
	}
	return true
}

func matchExpr(labels map[string]string, req model.LabelSelectorRequirement) bool {
	val, ok := labels[req.Key]
	switch req.Operator {
	case "In":
		return ok && contains(req.Values, val)
	case "NotIn":
		return !ok || !contains(req.Values, val)
	case "Exists":
		return ok
	case "DoesNotExist":
		return !ok
	case "Gt", "Lt":
		return false
	default:
		return false
	}
}

func MatchNodeSelector(node Node, selector map[string]string) bool {
	for k, v := range selector {
		if node.Labels[k] != v {
			return false
		}
	}
	return true
}

func MatchNodeAffinity(node Node, aff *model.NodeAffinity) bool {
	if aff == nil || len(aff.Required) == 0 {
		return true
	}
	for _, term := range aff.Required {
		if matchNodeTerm(node, term) {
			return true
		}
	}
	return false
}

func MatchVolumeAffinity(node Node, terms []model.NodeSelectorTerm) bool {
	if len(terms) == 0 {
		return true
	}
	for _, term := range terms {
		if matchNodeTerm(node, term) {
			return true
		}
	}
	return false
}

func matchNodeTerm(node Node, term model.NodeSelectorTerm) bool {
	for _, req := range term.MatchExpressions {
		if !matchExpr(node.Labels, req) {
			return false
		}
	}
	for _, req := range term.MatchFields {
		val := ""
		switch req.Key {
		case "metadata.name":
			val = node.Name
		default:
			return false
		}
		labels := map[string]string{req.Key: val}
		if !matchExpr(labels, req) {
			return false
		}
	}
	return true
}

func contains(in []string, v string) bool {
	for _, s := range in {
		if s == v {
			return true
		}
	}
	return false
}
