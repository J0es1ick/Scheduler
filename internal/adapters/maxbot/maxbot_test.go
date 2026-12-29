package maxbot

import (
	"context"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/jmoiron/sqlx"

	"github.com/SchedulerTeam/Scheduler/internal/application/maxchannel"
	"github.com/SchedulerTeam/Scheduler/internal/application/messenger"
	"github.com/SchedulerTeam/Scheduler/internal/domain"
	"github.com/SchedulerTeam/Scheduler/internal/infrastructure/database"
	"github.com/SchedulerTeam/Scheduler/internal/infrastructure/postgres"
	"github.com/SchedulerTeam/Scheduler/internal/infrastructure/postgres/accounts"
	"github.com/SchedulerTeam/Scheduler/internal/infrastructure/postgres/aistore"
	"github.com/SchedulerTeam/Scheduler/internal/infrastructure/postgres/channels"
	"github.com/SchedulerTeam/Scheduler/internal/infrastructure/postgres/maxstore"
)

func TestMaxAPI(t *testing.T) {
	for _, base := range []string{"http://bot.test", "https://u@bot.test", "https://bot.test:9443", "https://bot.test?token=x"} {
		if New(nil, nil, "example", "secret", base) != nil {
			t.Fatal(base)
		}
	}
	b := New(nil, nil, "example", "secret", "https://bot.test/")
	if b.URL() != "https://bot.test/api/max/webhook" {
		t.Fatal(b.URL())
	}
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "example" || r.RequestURI != "/subscriptions" || r.Method != "POST" {
			t.Error("wrong request")
		}
		var body struct {
			URL, Secret string
			Types       []string `json:"update_types"`
		}
		if json.NewDecoder(r.Body).Decode(&body) != nil || body.URL != b.URL() || body.Secret != "secret" || len(body.Types) != 2 {
			t.Error(body)
		}
		fmt.Fprint(w, `{"success":true}`)
	}))
	defer server.Close()
	if err := b.AddTrustedCA("not a certificate"); err == nil {
		t.Fatal("accepted invalid PEM")
	}
	cert := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: server.Certificate().Raw})
	if err := b.AddTrustedCA(string(cert)); err != nil {
		t.Fatal(err)
	}
	b.endpoint = server.URL
	if err := b.Register(t.Context()); err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		secret, payload string
		want            int
	}{
		{"wrong", "{}", 403}, {"secret", "[", 400}, {"secret", `{"update_type":"message_created","message":{"sender":{"user_id":42},"recipient":{"chat_type":"chat"},"body":{"mid":"m","text":"abc"}}}`, 200},
		{"secret", `{"update_type":"message_created","message":{"sender":{"user_id":42,"is_bot":true},"recipient":{"chat_type":"dialog"},"body":{"mid":"m","text":"abc"}}}`, 200},
	} {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest("POST", WebhookPath, strings.NewReader(test.payload))
		req.Header.Set("X-Max-Bot-Api-Secret", test.secret)
		b.ServeHTTP(rec, req)
		if rec.Code != test.want {
			t.Fatal(rec.Code)
		}
	}
}

func TestMaxDialogAndChannelIsolation(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	db := maxDB(t)
	for _, id := range []string{"alpha", "beta"} {
		if _, err := postgres.NewUniversityRepository(db).CreateUniversity(ctx, id, id, id, "", true); err != nil {
			t.Fatal(err)
		}
		if _, err := postgres.NewGroupRepository(db).CreateGroup(ctx, id+"-1", id, "ABC-1", true); err != nil {
			t.Fatal(err)
		}
	}
	b := New(maxstore.New(db), aistore.New(db), "testvalue", "secret", "https://bot.test")
	tg := channels.NewScope(db, messenger.Telegram)
	item, err := tg.Read(ctx)
	if err != nil || !item.Includes("alpha") {
		t.Fatal(item, err)
	}
	item.All = false
	item.IDs = []string{"alpha"}
	if _, err = channels.Save(ctx, db, item); err != nil {
		t.Fatal(err)
	}
	if _, err = channels.Save(ctx, db, item); err != messenger.ErrConflict {
		t.Fatal(err)
	}
	item, err = b.services.Scope.Read(ctx)
	if err != nil || item.Enabled {
		t.Fatal(item, err)
	}
	item.Enabled = true
	item.All = false
	item.IDs = []string{"missing"}
	if _, err = channels.Save(ctx, db, item); err != messenger.ErrInvalid {
		t.Fatal(err)
	}
	item.IDs = []string{"beta"}
	item, err = channels.Save(ctx, db, item)
	if err != nil {
		t.Fatal(err)
	}
	if allowed, err := tg.Allows(ctx, "beta"); err != nil || allowed {
		t.Fatal(allowed, err)
	}
	db.MustExec("INSERT INTO users(id) VALUES('42')")
	if err := accounts.NewUserRepository(db).SetTeacher(ctx, "42", "beta", "Семёнов И. В."); err == nil {
		t.Fatal("disabled Telegram university accepted")
	}
	if err := accounts.NewSubscriptionRepository(db).SubscribeAndSetDefault(ctx, "disabled", "42", "beta-1"); err == nil {
		t.Fatal("disabled group accepted")
	}
	from := time.Now().AddDate(0, 0, -10)
	to := time.Now().AddDate(0, 0, 10)
	if _, err := postgres.NewSemesterRepository(db).CreateSemester(ctx, "term", "beta", "Term", from, to); err != nil {
		t.Fatal(err)
	}
	for day := 1; day <= 7; day++ {
		if err := postgres.NewLessonRepository(db).UpsertLesson(ctx, domain.Lesson{
			ID: fmt.Sprintf("lesson-%d", day), UniversityID: "beta", SemesterID: "term", GroupID: "beta-1", DayOfWeek: day,
			TimeStart: "08:00", TimeEnd: "09:35", WeekType: domain.WeekTypeEvery, Subject: "Лекция", Teacher: "Семёнов И. В.",
			Type: domain.LessonTypeLecture, Room: "111", ValidFrom: &from, ValidTo: &to, UpdatedAt: time.Now(),
		}); err != nil {
			t.Fatal(err)
		}
	}
	replies := make(chan string, 10)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/uploads" {
			w.WriteHeader(415)
			return
		}
		if r.RequestURI != "/messages?user_id=42" || r.Header.Get("Authorization") != "testvalue" {
			t.Error("wrong request")
		}
		var body struct{ Text string }
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Error(err)
		}
		replies <- body.Text
		fmt.Fprint(w, "{}")
	}))
	defer server.Close()
	b.endpoint = server.URL
	for i, test := range []struct{ input, expected string }{
		{"/start", "beta"}, {"/language en", "English"}, {"/change", "Choose a university"}, {"1", "Teacher"}, {"/language ru", "Язык изменён"}, {"/change", "Выберите вуз"}, {"1", "роль"}, {"1", "группы"}, {"ABC-1", "ABC-1"}, {"1", "Лекция"}, {"/tomorrow", "Семёнов"},
		{"/change", "beta"}, {"1", "роль"}, {"2", "фамилию"}, {"семенов", "Семёнов"}, {"1", "ABC-1"}, {"/reset", "Аккаунт Scheduler"},
	} {
		payload := fmt.Sprintf(`{"update_type":"message_created","message":{"sender":{"user_id":42},"recipient":{"chat_type":"dialog"},"body":{"mid":"m%d","text":"%s"}}}`, i, test.input)
		if i == 0 {
			payload = `{"update_type":"bot_started","timestamp":123,"user":{"user_id":42}}`
		}
		for repeat := 0; repeat < 2; repeat++ {
			rec := httptest.NewRecorder()
			req := httptest.NewRequest("POST", WebhookPath, strings.NewReader(payload))
			req.Header.Set("X-Max-Bot-Api-Secret", "secret")
			b.ServeHTTP(rec, req)
			if rec.Code != 200 {
				t.Fatal(rec.Code)
			}
		}
		if err := b.process(ctx); err != nil {
			t.Fatal(err)
		}
		if err := b.process(ctx); err != nil {
			t.Fatal(err)
		}
		if len(replies) != 1 {
			t.Fatal("unexpected deliveries", i, len(replies))
		}
		reply := <-replies
		if !strings.Contains(reply, test.expected) || strings.Contains(reply, "alpha") {
			t.Fatal(i, reply)
		}
	}
	var count int
	if err = db.Get(&count, "SELECT COUNT(*) FROM max_profiles"); err != nil || count != 1 {
		t.Fatal(count, err)
	}
	if err = db.Get(&count, "SELECT COUNT(*) FROM users WHERE id='42' AND teacher_id IS NULL AND default_group_id IS NULL"); err != nil || count != 1 {
		t.Fatal(count, err)
	}
	msg, err := b.interact(ctx, "export", 42, &profile{Stage: "ready"}, "Расписание на неделю CSV")
	if err != nil || !strings.Contains(msg, "#account=") {
		t.Fatalf("file fallback %q %v", msg, err)
	}
	loc, err := time.LoadLocation("Europe/Moscow")
	if err != nil {
		t.Fatal(err)
	}
	tomorrow := time.Now().In(loc).AddDate(0, 0, 1)
	now := time.Date(tomorrow.Year(), tomorrow.Month(), tomorrow.Day(), 7, 56, 0, 0, loc)
	db.MustExec("UPDATE max_delivery_settings SET daily_time='07:00',reminder_minutes=5 WHERE max_id=42")
	for range 2 {
		if err = b.tick(ctx, now); err != nil {
			t.Fatal(err)
		}
	}
	if len(replies) != 2 {
		t.Fatalf("daily + reminder, got %d", len(replies))
	}
	for range 2 {
		if text := <-replies; !strings.Contains(text, "Лекция") || !strings.Contains(text, "ABC-1") {
			t.Fatal(text)
		}
	}
	item.Enabled = false
	if _, err = channels.Save(ctx, db, item); err != nil {
		t.Fatal(err)
	}
	if err = b.tick(ctx, now.AddDate(0, 0, 1)); err != nil || len(replies) != 0 {
		t.Fatal("disabled deliveries", err)
	}
	rec := httptest.NewRecorder()
	req := httptest.NewRequest("POST", WebhookPath, strings.NewReader(`{"update_type":"bot_started","timestamp":124,"user":{"user_id":42}}`))
	req.Header.Set("X-Max-Bot-Api-Secret", "secret")
	b.ServeHTTP(rec, req)
	if err = db.Get(&count, "SELECT COUNT(*) FROM max_inbox WHERE finished_at IS NULL"); err != nil || count != 0 {
		t.Fatal(count, err)
	}
}

func maxDB(t *testing.T) *sqlx.DB {
	t.Helper()
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("requires TEST_DATABASE_URL")
	}
	ctx := t.Context()
	root, err := sqlx.ConnectContext(ctx, "pgx", dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { root.Close() })
	schema := "max_test_" + strings.ReplaceAll(uuid.NewString(), "-", "")
	root.MustExec("CREATE SCHEMA " + schema)
	t.Cleanup(func() { root.MustExec("DROP SCHEMA " + schema + " CASCADE") })
	u, err := url.Parse(dsn)
	if err != nil {
		t.Fatal(err)
	}
	query := u.Query()
	query.Set("search_path", schema)
	u.RawQuery = query.Encode()
	db, err := sqlx.ConnectContext(ctx, "pgx", u.String())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	db.SetMaxOpenConns(1)
	if err := database.ApplyMigrations(ctx, db); err != nil {
		t.Fatal(err)
	}
	return db
}

func TestMaxInboxRejectsStaleAttempts(t *testing.T) {
	ctx := t.Context()
	db := maxDB(t)
	db.MustExec("UPDATE messenger_settings SET enabled=true WHERE channel='max'")
	store := maxstore.New(db)
	if err := store.Enqueue(ctx, "message", 42, "hello"); err != nil {
		t.Fatal(err)
	}
	first, err := store.Claim(ctx)
	if err != nil || first == nil {
		t.Fatal(first, err)
	}
	first.Response = "first"
	if err := store.SaveReply(ctx, *first, []byte("invalid")); err == nil {
		t.Fatal("invalid dialog state persisted")
	}
	db.MustExec("UPDATE max_inbox SET next_at=now() WHERE id='message'")
	current, err := store.Claim(ctx)
	if err != nil || current == nil || current.Attempts != first.Attempts+1 || current.Response != "" || current.Input != "hello" {
		t.Fatal(current, err)
	}
	if err := store.SaveReply(ctx, *first, []byte("{}")); err != nil {
		t.Fatal(err)
	}
	if err := store.Retry(ctx, *first, 0); err != nil {
		t.Fatal(err)
	}
	if next, err := store.Claim(ctx); err != nil || next != nil {
		t.Fatal("stale worker rescheduled the job", next, err)
	}
	if err := store.Finish(ctx, *first); err != nil {
		t.Fatal(err)
	}
	if ok, err := store.CanSend(ctx, *current); err != nil || !ok {
		t.Fatal("stale worker finished the job", err)
	}
	if state, err := store.LoadDialog(ctx, current.User); err != nil || len(state) > 0 {
		t.Fatal("stale worker wrote dialog state", err)
	}
	current.Response = "second"
	if err := store.SaveReply(ctx, *current, []byte("{}")); err != nil {
		t.Fatal(err)
	}
	if err := store.Retry(ctx, *current, 0); err != nil {
		t.Fatal(err)
	}
	retry, err := store.Claim(ctx)
	if err != nil || retry == nil || retry.Response != "second" || retry.Input != "" {
		t.Fatal(retry, err)
	}
}

func TestMaxDeliveryResumesFromCurrentAttempt(t *testing.T) {
	ctx := t.Context()
	db := maxDB(t)
	if _, err := aistore.New(db).EnsureMax(ctx, 43); err != nil {
		t.Fatal(err)
	}
	store := maxstore.New(db)
	now := time.Now()
	claim := func(minutes int) *maxchannel.Delivery {
		t.Helper()
		d, err := store.ClaimDelivery(ctx, 43, "daily", now.Add(time.Duration(minutes)*time.Minute), now.Add(time.Hour))
		if err != nil {
			t.Fatal(err)
		}
		return d
	}
	first := claim(0)
	if first == nil || claim(1) != nil {
		t.Fatal("expected a single active delivery")
	}
	if err := store.AdvanceDelivery(ctx, *first, false); err != nil {
		t.Fatal(err)
	}
	second := claim(2)
	if second == nil || second.Progress != 1 {
		t.Fatal(second)
	}
	third := claim(4)
	if third == nil || third.Progress != 1 {
		t.Fatal(third)
	}
	if err := store.StopDelivery(ctx, *second); err != nil {
		t.Fatal(err)
	}
	if err := store.AdvanceDelivery(ctx, *second, true); err != nil {
		t.Fatal(err)
	}
	last := claim(6)
	if last == nil || last.Progress != 1 {
		t.Fatal("stale worker changed delivery", last)
	}
	if err := store.AdvanceDelivery(ctx, *last, true); err != nil {
		t.Fatal(err)
	}
	if done := claim(8); done != nil {
		t.Fatalf("completed job was reclaimed: %v", done)
	}
}
