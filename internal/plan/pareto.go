package plan

import "sort"

// paretoSelect returns a bounded non-dominated feasible set with deterministic ties.
func paretoSelect(scenarios []ScenarioResult, strategy StrategyName, policy Policy) []ScenarioResult {
	var feasible []ScenarioResult
	for _, s := range scenarios {
		if s.Kind == ScenarioBaseline {
			continue
		}
		if !s.Feasible {
			continue
		}
		if s.CrossCloudInformational && s.Kind == ScenarioReplaceNodes {
			// Informational cross-cloud-only results are not selected for action.
			allCross := true
			for _, r := range s.ReplaceableNodes {
				if !r.CrossCloud {
					allCross = false
					break
				}
			}
			if allCross && len(s.ReplaceableNodes) > 0 {
				continue
			}
		}
		feasible = append(feasible, s)
	}
	if len(feasible) == 0 {
		return nil
	}

	var front []ScenarioResult
	for i, a := range feasible {
		dominated := false
		for j, b := range feasible {
			if i == j {
				continue
			}
			if dominates(b, a, strategy) {
				dominated = true
				break
			}
		}
		if !dominated {
			front = append(front, a)
		}
	}
	sort.SliceStable(front, func(i, j int) bool {
		return better(front[i], front[j], strategy)
	})
	limit := 5
	if policy.SearchBudget > 0 && policy.SearchBudget < limit {
		limit = policy.SearchBudget
	}
	if len(front) > limit {
		front = front[:limit]
	}
	return front
}

func dominates(a, b ScenarioResult, strategy StrategyName) bool {
	// a dominates b if a is >= on all objectives and > on at least one.
	type obj struct{ save, disrupt, nodes, fail int64 }
	score := func(s ScenarioResult) obj {
		fail := int64(0)
		if s.FailureToleranceOK {
			fail = 1
		}
		return obj{
			save:    int64(s.PotentialMonthlySave),
			disrupt: -int64(s.DisruptionEstimate), // higher is better
			nodes:   int64(s.RemainingNodeCount),
			fail:    fail,
		}
	}
	x, y := score(a), score(b)
	ge := x.save >= y.save && x.disrupt >= y.disrupt && x.nodes >= y.nodes
	gt := x.save > y.save || x.disrupt > y.disrupt || x.nodes > y.nodes
	if strategy == StrategyConservative {
		ge = ge && x.fail >= y.fail
		gt = gt || x.fail > y.fail
	}
	return ge && gt
}

func better(a, b ScenarioResult, strategy StrategyName) bool {
	switch strategy {
	case StrategyConservative:
		if a.FailureToleranceOK != b.FailureToleranceOK {
			return a.FailureToleranceOK
		}
		if a.RemainingNodeCount != b.RemainingNodeCount {
			return a.RemainingNodeCount > b.RemainingNodeCount
		}
		if a.DisruptionEstimate != b.DisruptionEstimate {
			return a.DisruptionEstimate < b.DisruptionEstimate
		}
		if a.PotentialMonthlySave != b.PotentialMonthlySave {
			return a.PotentialMonthlySave > b.PotentialMonthlySave
		}
	case StrategyCostFocused:
		if a.PotentialMonthlySave != b.PotentialMonthlySave {
			return a.PotentialMonthlySave > b.PotentialMonthlySave
		}
		if a.DisruptionEstimate != b.DisruptionEstimate {
			return a.DisruptionEstimate < b.DisruptionEstimate
		}
	default: // balanced
		if a.PotentialMonthlySave != b.PotentialMonthlySave {
			return a.PotentialMonthlySave > b.PotentialMonthlySave
		}
		if a.RemainingNodeCount != b.RemainingNodeCount {
			return a.RemainingNodeCount > b.RemainingNodeCount
		}
		if a.DisruptionEstimate != b.DisruptionEstimate {
			return a.DisruptionEstimate < b.DisruptionEstimate
		}
	}
	return string(a.Kind) < string(b.Kind)
}
