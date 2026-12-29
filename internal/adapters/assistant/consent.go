package assistant

import (
	"context"
	"crypto/rand"
	"math/big"
	"regexp"
	"strings"

	"github.com/SchedulerTeam/Scheduler/internal/application/conversation"
	"github.com/SchedulerTeam/Scheduler/internal/application/dialogue"
	"github.com/SchedulerTeam/Scheduler/internal/domain/searchtext"
)

var private = regexp.MustCompile(`(?i)(?:https?://|@|\+?\d[\s()0-9-]{8,}\d|[0-9a-f]{16,}|[a-z0-9_-]{32,}|(?:код|пароль|токен|телефон|почта|ключ)\s)`)

func looksSensitive(s string) bool { return private.MatchString(s) }

var safeTerms = func() map[string]bool {
	result := map[string]bool{}
	for _, word := range strings.Fields("а я у мне мой мои нашу нашей нас мне на до от когда как почему что чо че это там тут сейчас тогда сегодня завтра послезавтра вчера через день сколько времени к когда во сколько начало конец заканчиваются заканчивается начнутся начинается будет будут ли есть нет пары пар пару пара занятия занятий занятие расписание расписа расписон распиши покажи покажешь подскажи скажи напомни пожалуйста какое какая какие какой по раз завтра первая первой последняя последней следующая следующей текущая текущей в во и с для после перед время обед обеда окно окна перерыв перерывы свободно свободен понедельник вторник среду четверг пятницу субботу воскресенье пн вт ср чт пт сб вс неделю недели следующую эту две один два три минут часа преподаватель преподавателя аудитория где учеба сегодня ближайшая ближайшее не верно неправильно имел имела виду про именно только еще нужно вообще да правильно так же то время начало первой второй третьей нужно идти ехать универ вуз") {
		result[word] = true
	}
	return result
}()

func cleanExample(text string) string {
	if looksSensitive(text) || strings.ContainsAny(text, "0123456789/\\") {
		return ""
	}
	words := searchtext.Tokens(text)
	if len(words) < 2 || len(words) > 22 {
		return ""
	}
	for _, v := range words {
		if !safeTerms[v] {
			return ""
		}
	}
	return strings.Join(words, " ")
}

func (t *turn) sample(ctx context.Context, tx conversation.Transaction) error {
	if !t.acct.Consent || t.execute || t.next != nil || len(t.analysis.Actions) != 1 || t.Lesson != "" {
		return nil
	}
	a := t.analysis.Actions[0]
	if a.Intent != "schedule" && a.Intent != "unknown" && a.Intent != "next_lesson" {
		return nil
	}
	text := cleanExample(t.Text)
	if text == "" {
		return nil
	}
	reason := "unknown"
	if t.analysis.Relation == "repair" || dialogue.ContainsAny(text, "неправильно", "имел в виду") {
		reason = "correction"
	} else if t.analysis.Confidence < dialogue.MinConfidence {
		reason = "uncertain"
	} else if a.Intent != "unknown" {
		n, err := rand.Int(rand.Reader, big.NewInt(100))
		if err != nil || n.Sign() != 0 {
			return err
		}
		reason = "sample"
	}
	return tx.AddExample(ctx, text, reason)
}
