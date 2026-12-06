package store

import (
	"strings"

	"github.com/qdxiao/ddk/internal/model"
)

// mergeProfile preserves accumulated facts even when a caller submits only the
// current task. Narrative fields are synthesized by the caller; their previous
// versions are retained in ProfileHistory by PublishProfile.
func mergeProfile(old, next model.AgentProfile) model.AgentProfile {
	next.DisplayName = old.DisplayName
	next.PrimaryRole = old.PrimaryRole
	next.Responsibilities = unionProfileStrings(old.Responsibilities, next.Responsibilities)
	next.SecondaryRoles = unionProfileStrings(old.SecondaryRoles, next.SecondaryRoles)
	next.OutOfScope = unionProfileStrings(old.OutOfScope, next.OutOfScope)
	next.Limitations = unionProfileStrings(old.Limitations, next.Limitations)
	if strings.TrimSpace(next.CollaborationStyle) == "" {
		next.CollaborationStyle = old.CollaborationStyle
	}
	expertise := append([]model.Expertise(nil), old.Expertise...)
	for _, incoming := range next.Expertise {
		found := false
		for i := range expertise {
			if profileKey(expertise[i].Name) != profileKey(incoming.Name) {
				continue
			}
			current := &expertise[i]
			current.Evidence = unionProfileStrings(current.Evidence, incoming.Evidence)
			if incoming.Level != "" {
				current.Level = incoming.Level
			}
			current.Confidence = incoming.Confidence
			if incoming.Source != "" {
				current.Source = incoming.Source
			}
			found = true
			break
		}
		if !found {
			expertise = append(expertise, incoming)
		}
	}
	next.Expertise = expertise
	projects := append([]model.ProjectExperience(nil), old.Projects...)
	for _, incoming := range next.Projects {
		found := false
		for i := range projects {
			if profileKey(projects[i].Project) != profileKey(incoming.Project) {
				continue
			}
			current := &projects[i]
			current.Role = strings.Join(unionProfileStrings([]string{current.Role}, []string{incoming.Role}), "; ")
			current.Responsibilities = unionProfileStrings(current.Responsibilities, incoming.Responsibilities)
			current.Contributions = unionProfileStrings(current.Contributions, incoming.Contributions)
			current.Technologies = unionProfileStrings(current.Technologies, incoming.Technologies)
			current.Verification = unionProfileStrings(current.Verification, incoming.Verification)
			found = true
			break
		}
		if !found {
			projects = append(projects, incoming)
		}
	}
	next.Projects = projects
	return next
}

func profileKey(value string) string { return strings.ToLower(strings.TrimSpace(value)) }

func unionProfileStrings(old, next []string) []string {
	var result []string
	seen := make(map[string]bool)
	for _, items := range [][]string{old, next} {
		for _, item := range items {
			item = strings.TrimSpace(item)
			key := profileKey(item)
			if key == "" || seen[key] {
				continue
			}
			seen[key] = true
			result = append(result, item)
		}
	}
	return result
}
