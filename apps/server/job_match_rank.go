package main

import (
	"fmt"
	"slices"
	"strings"
)

// Internal ordering only, not an ability score. Cap repeated achievements so
// a long history cannot outweigh the skills needed for this particular job.
func (s *matchStudent) fit() int {
	n := 12*len(s.Skills) + 3*len(s.Milestones) + 5*min(3, s.teamProjects) + 3*min(2, s.personalProjects)
	n += 3 * min(2, s.contributionProjects)
	for _, level := range s.levels {
		n += level
	}
	if s.sameProject {
		n += 6
	}
	n += min(3, s.CollaboratorCount) + min(2, s.FollowupCount)
	if s.AcceptedCount > 0 {
		n += 4 * s.OnTimeCount / s.AcceptedCount
	}
	return n - 3*min(4, s.ActiveCount)
}

func (s *matchStudent) prepare(reqs []jobMatchRequirement) {
	for _, k := range dimensions {
		if s.proven[k] {
			s.Skills = append(s.Skills, k)
		}
	}
	for i, r := range reqs {
		for _, k := range r.Skills {
			if s.proven[k] {
				s.Milestones = append(s.Milestones, i)
				break
			}
		}
	}
	if s.teamProjects > 0 {
		s.Reasons = append(s.Reasons, fmt.Sprintf("在 %d 个已验收的相关项目中提交了个人贡献", s.teamProjects))
	}
	if s.contributionProjects > 0 {
		s.Reasons = append(s.Reasons, fmt.Sprintf("%d 份贡献说明提到了本次所需技能", s.contributionProjects))
	}
	if s.personalProjects > 0 {
		s.Reasons = append(s.Reasons, fmt.Sprintf("独立通过 %d 个相关项目", s.personalProjects))
	}
	if len(s.levels) > 0 {
		s.Reasons = append(s.Reasons, fmt.Sprintf("%d 项所需能力已有有效评级", len(s.levels)))
	}
	if s.sameProject {
		s.Reasons = append(s.Reasons, "做过同一关联项目")
	}
}

// First choose a leader with relevant evidence. Prefer someone who can
// actually claim a job. In the absence of one, only suggest a former lead
// or a student with a current coordination rating.
func pickLeader(pool []*matchStudent) *matchStudent {
	var best *matchStudent
	top := 0
	for _, s := range pool {
		if !s.CanLead && s.LeaderCount == 0 && s.coordination == 0 {
			continue
		}
		score := s.fit() + 10*min(3, s.LeaderCount) + 2*s.coordination
		if best == nil || (s.CanLead && !best.CanLead) || (s.CanLead == best.CanLead && score > top) {
			best, top = s, score
		}
	}
	return best
}

func commonGroups(groups []growthOrg, s *matchStudent) []growthOrg {
	return slices.DeleteFunc(slices.Clone(groups), func(o growthOrg) bool { _, ok := s.groups[o.ID]; return !ok })
}

func (result *jobMatchResult) recommend(roster []*matchStudent) {
	result.PoolCount = len(roster)
	pool := []*matchStudent{}
	for _, s := range roster {
		if len(s.proven) == 0 {
			continue
		}
		s.prepare(result.Requirements)
		pool = append(pool, s)
	}
	result.MatchedCount = len(pool)
	covered := map[string]bool{}
	var groups []growthOrg
	selectStudent := func(s *matchStudent) {
		for _, k := range s.Skills {
			covered[k] = true
		}
		pool = slices.DeleteFunc(pool, func(p *matchStudent) bool { return p == s })
	}
	leader := pickLeader(pool)
	if leader != nil {
		reason := "现任小组组长"
		if leader.LeaderCount > 0 {
			reason = fmt.Sprintf("带队通过 %d 个项目", leader.LeaderCount)
		} else if leader.coordination > 0 {
			reason = fmt.Sprintf("项目统筹评级 %d 级", leader.coordination)
		}
		leader.Reasons = append([]string{reason}, leader.Reasons...)
		result.Leader = &leader.jobMatchCandidate
		groups = leader.leads
		selectStudent(leader)
	}
	// Reserve the leader seat even when it is vacant. Greedily prioritize
	// missing skills, then relevant evidence and a shared claimable group.
	for len(pool) > 0 && len(result.Members) < result.TeamSize-1 {
		var best *matchStudent
		var bestNew []string
		top := 0
		for _, s := range pool {
			fresh := []string{}
			for _, k := range s.Skills {
				if !covered[k] {
					fresh = append(fresh, k)
				}
			}
			score := s.fit()
			if len(commonGroups(groups, s)) > 0 {
				score += 8
			}
			if leader != nil && leader.partners[s.UserID] {
				score += 2
			}
			if best == nil || len(fresh) > len(bestNew) || (len(fresh) == len(bestNew) && score > top) {
				best, top, bestNew = s, score, fresh
			}
		}
		if leader != nil && leader.partners[best.UserID] {
			best.Reasons = append(best.Reasons, "曾与建议组长共同交付并通过验收")
		}
		if len(bestNew) > 0 {
			var indexes []string
			for i, r := range result.Requirements {
				for _, k := range bestNew {
					if slices.Contains(r.Skills, k) {
						indexes = append(indexes, fmt.Sprint(i+1))
						break
					}
				}
			}
			best.Reasons = append([]string{"补充里程碑 " + strings.Join(indexes, "、") + " 所需能力"}, best.Reasons...)
		}
		groups = commonGroups(groups, best)
		result.Members = append(result.Members, best.jobMatchCandidate)
		selectStudent(best)
	}
	if len(result.Members) > 0 && len(groups) > 0 {
		result.ReadyGroup = &groups[0]
	}
	for i := range result.Requirements {
		r := &result.Requirements[i]
		for _, k := range r.Skills {
			if !covered[k] {
				r.MissingSkills = append(r.MissingSkills, k)
			}
		}
	}
	slices.SortStableFunc(pool, func(a, b *matchStudent) int { return b.fit() - a.fit() })
	for _, s := range pool[:min(8, len(pool))] {
		result.Alternatives = append(result.Alternatives, s.jobMatchCandidate)
	}
}
