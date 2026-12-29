package admin

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/SchedulerTeam/Scheduler/internal/adapters/assistant"
	"github.com/SchedulerTeam/Scheduler/internal/application/backoffice"
)

func (s *Server) handleAccount(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "private, no-store")
	var in backoffice.AccessRequest
	if decodeJSON(w, r, &in) != nil || len(in.Token) != 32 || len(in.Code) > 128 {
		writeAPIError(w, 400, "Некорректная ссылка")
		return
	}
	key := "account:" + s.requestIP(r)
	if ok, _ := s.logins.allowed(key, time.Now()); !ok {
		writeAPIError(w, 429, "Слишком много попыток")
		return
	}
	if (in.Action == "status" || strings.HasPrefix(in.Action, "download:")) && s.download(w, r, in) {
		return
	}
	if in.Action == "export" {
		owner, err := s.store.SessionOwner(r.Context(), in.Token)
		if err != nil {
			writeAPIError(w, 403, "Ссылка устарела")
			return
		}
		data, err := s.store.Accounts.ExportUserData(r.Context(), owner)
		if err != nil {
			s.personalError(w, err)
			return
		}
		writeJSON(w, 200, data)
		return
	}
	out, err := s.store.Access(r.Context(), in)
	if err != nil {
		s.logins.failed(key, time.Now())
		writeAPIError(w, 409, "Ссылка или код недействительны, либо данные изменились. Откройте /account заново.")
		return
	}
	writeJSON(w, 200, out)
}

func (s *Server) download(w http.ResponseWriter, r *http.Request, in backoffice.AccessRequest) bool {
	data, err := s.store.DownloadData(r.Context(), in.Token)
	if err != nil {
		return false
	}
	var files []assistant.File
	if json.Unmarshal(data, &files) != nil {
		return false
	}
	out := backoffice.AccessResult{Message: "Личная ссылка на файлы расписания действует 10 минут."}
	for i, f := range files {
		action := "download:" + strconv.Itoa(i) + ":" + f.Name
		if in.Action == action {
			w.Header().Set("Content-Type", "application/octet-stream")
			w.Header().Set("Content-Disposition", "attachment; filename="+f.Name)
			_, _ = w.Write(f.Data)
			return true
		}
		out.Actions = append(out.Actions, action)
	}
	if in.Action != "status" {
		return false
	}
	writeJSON(w, 200, out)
	return true
}
