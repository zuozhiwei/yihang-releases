package main

import (
	"allstack/internal/content"
	"allstack/internal/offlinecatalog"
	"context"
	"encoding/json"
	"errors"
	"strings"
)

var errDisconnected = errors.New("暂时无法连接云端，请检查网络后重试")
var errOfflineMode = errors.New("已开启离线练习，可在“账号与设置”中关闭")

func (d *Desktop) loadResources(ctx context.Context, path string, trial bool) error {
	if path != "" {
		batch, err := offlinecatalog.Read(ctx, path)
		if err != nil {
			return err
		}
		if err = d.cache.SeedPublishedPreview(ctx, batch); err != nil {
			return err
		}
		d.release = batch.ToVersion
		d.offlineTasks = map[string]content.Record{}
		for _, task := range batch.Upserts["tasks"] {
			d.offlineTasks[task.ID] = task
		}
	}
	mode, err := d.store.Read(ctx, "device", "offline-mode")
	if err != nil {
		return err
	}
	enabled := trial
	if string(mode) != "null" {
		if err = json.Unmarshal(mode, &enabled); err != nil {
			return err
		}
	}
	d.offlineMode.Store(enabled)
	return nil
}

func (d *Desktop) setOffline(ctx context.Context, raw json.RawMessage) (serverSettings, error) {
	if string(raw) != "true" && string(raw) != "false" {
		return serverSettings{}, errors.New("请选择是否离线练习")
	}
	d.serverMu.Lock()
	defer d.serverMu.Unlock()
	if err := d.store.Save(ctx, "device", "offline-mode", raw); err != nil {
		return serverSettings{}, err
	}
	d.servers.Offline = string(raw) == "true"
	d.offlineMode.Store(d.servers.Offline)
	return d.servers, nil
}

// Network failures can fall back to a local attempt. Identity errors, invalid
// requests and grading conflicts must remain visible to the student.
func (d *Desktop) requestCloud(ctx context.Context, op operation) (any, error) {
	if !d.offlineMode.Load() {
		result, err := d.cloudCall(ctx, op.Method, op.Path, op.Value)
		if !errors.Is(err, errDisconnected) && !errors.Is(err, errOfflineMode) {
			return result, err
		}
	}
	if op.Method == "GET" && op.Path == "/api/me" {
		return d.offlineMe(ctx)
	}
	if _, ok := quizRoute(op.Method, op.Path); ok {
		return d.offlineQuiz(ctx, op.Method, op.Path, op.Value)
	}
	if d.offlineMode.Load() {
		return nil, errOfflineMode
	}
	return nil, errDisconnected
}

type offlineProfile struct {
	offlineQuizSummary
	ID          string `json:"id"`
	Username    string `json:"username"`
	Role        string `json:"role"`
	XP          int    `json:"xp"`
	Offline     bool   `json:"offline"`
	ModeOffline bool   `json:"modeOffline"`
}

// Keep only progress and confirmed totals, never credentials or the private
// profile returned by other account endpoints.
func (d *Desktop) cacheProfile(ctx context.Context, profile string, raw json.RawMessage) error {
	var me offlineProfile
	if err := json.Unmarshal(raw, &me); err != nil {
		return err
	}
	if me.ID != profile {
		return nil
	}
	saved, err := json.Marshal(me)
	if err != nil {
		return err
	}
	return d.store.Save(ctx, profile, "@confirmed", saved)
}

func mergeTasks(first, second []offlineQuizTask) []offlineQuizTask {
	seen := map[string]bool{}
	list := []offlineQuizTask{}
	for _, items := range [][]offlineQuizTask{first, second} {
		for _, item := range items {
			if !seen[item.TaskID] {
				list = append(list, item)
				seen[item.TaskID] = true
			}
		}
	}
	return list
}

func (d *Desktop) offlineMe(ctx context.Context) (offlineProfile, error) {
	var me offlineProfile
	profile := d.currentProfile()
	saved, err := d.store.Read(ctx, profile, "@confirmed")
	if err != nil {
		return me, err
	}
	if err = json.Unmarshal(saved, &me); err != nil {
		return me, err
	}
	if me.ID != profile {
		me = offlineProfile{ID: profile, Username: "本机学习", Role: "guest"}
	}
	me.Offline, me.ModeOffline = true, d.offlineMode.Load()
	local, err := d.quizSummary(ctx)
	if err != nil {
		return me, err
	}
	batch, err := d.cache.List(ctx)
	if err != nil {
		return me, err
	}
	personal, err := d.localRecords(ctx, profile, batch)
	if err != nil {
		return me, err
	}
	for _, record := range personal {
		current := offlineQuizTask{TaskID: record.ID, TaskVersion: record.Version}
		if record.Pass != nil {
			local.Completion = append(local.Completion, current)
		}
		local.Progress = append(local.Progress, current)
		if record.Dirty {
			local.Pending++
		}
	}
	progress, err := d.store.PendingProgress(ctx, profile)
	if err != nil {
		return me, err
	}
	for _, item := range progress {
		local.Progress = append(local.Progress, offlineQuizTask{TaskID: item.TaskID, TaskVersion: item.TaskVersion})
	}
	me.Progress = mergeTasks(local.Progress, me.Progress)
	me.Completion = mergeTasks(local.Completion, me.Completion)
	me.Practice, me.Pending = local.Practice, local.Pending+len(progress)
	if profile != d.currentProfile() {
		return offlineProfile{}, errors.New("账号已切换，请刷新本机进度")
	}
	return me, nil
}

func (d *Desktop) rememberCloud(ctx context.Context, profile, method, path string, request, raw json.RawMessage) error {
	switch {
	case method == "GET" && path == "/api/me":
		return d.cacheProfile(ctx, profile, raw)
	case strings.HasPrefix(path, "/api/micro/"):
		return d.rememberQuiz(ctx, profile, method, path, request, raw)
	case method == "PUT" && strings.HasPrefix(path, "/api/me/checks/"):
		return d.confirmPass(ctx, profile, strings.TrimPrefix(path, "/api/me/checks/"), request)
	}
	return nil
}
