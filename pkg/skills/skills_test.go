package skills

import (
	"fmt"
	"testing"
)

func TestLoadSkills(t *testing.T) {
	loader := NewSkillLoader()
	for _, skill := range loader.ListSkills() {
		fmt.Printf("Loading %v\n", skill)
	}
}

func TestLoadSkillsSummary(t *testing.T) {
	loader := NewSkillLoader()
	fmt.Println(loader.LoadSkillsSummary())
}
