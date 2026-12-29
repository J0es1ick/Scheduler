package scheduleid

import (
	"crypto/sha256"
	"fmt"

	"github.com/SchedulerTeam/Scheduler/internal/domain/searchtext"
)

func GroupToken(groupID string) string {
	digest := sha256.Sum256([]byte(groupID))
	return fmt.Sprintf("%x", digest[:8])
}

func TeacherToken(universityID, teacherName string) string {
	value := searchtext.TokenKey(teacherName)
	digest := sha256.Sum256([]byte(universityID + "\x00" + value))
	return "t" + fmt.Sprintf("%x", digest[:8])
}

func UniversityToken(universityID string) string {
	digest := sha256.Sum256([]byte(universityID))
	return "~" + fmt.Sprintf("%x", digest[:8])
}

func IsUniversityToken(value string) bool {
	if len(value) != 17 || value[0] != '~' {
		return false
	}
	for _, char := range value[1:] {
		if (char < '0' || char > '9') && (char < 'a' || char > 'f') {
			return false
		}
	}
	return true
}
