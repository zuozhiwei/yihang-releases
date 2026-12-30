package content

import "testing"

// Freeze a pre-upgrade task independently of the current seed. The teacher
// has edited one course and will unpublish the other before the upgrade.
const oldWorkspace = `{
  "stages":[{"id":"computer","title":"电脑基础"}],
  "tasks":[
    {
      "id":"file-workspace",
      "title":"整理学习工作区",
      "kind":"file",
      "order":1,
      "stageId":"computer",
      "directory":"file-workspace",
      "summary":"创建能说明用途、扩展名正确的学习工作区。",
      "goal":"创建能说明用途、扩展名正确的学习工作区。",
      "prerequisites":["会打开系统文件管理器。"],
      "requirements":["创建 notes 和 assets 两个子目录。","在 notes 内建立 UTF-8 文本 readme.txt，首行写“我的学习笔记”。","开启扩展名显示后检查真实文件名。"],
      "deliverables":["notes/readme.txt","assets/.gitkeep 或自制资料"],
      "standards":["两个目录存在；笔记文件名和正文符合要求。"],
      "commonErrors":["误存成 readme.txt.txt。","选择了上一级目录。","Git 提交没有包含空目录。"],
      "rule":{"cases":[{"caseId":"notes","type":"file","path":"notes","kind":"directory"},{"caseId":"assets","type":"file","path":"assets","kind":"directory"},{"caseId":"note-text","type":"file","path":"notes/readme.txt","kind":"file","extension":".txt","contains":"我的学习笔记"}]},
      "evaluation":"auto",
      "aiPolicy":"restricted",
      "aiScope":"先自己完成并保留过程提交。可请 AI 解释术语或报错，禁止直接使用生成的完整答案。验收时应能说明关键步骤。",
      "xp":20,
      "tutorialXp":5
    }
  ],
  "courses":[
    {"id":"computer-course","stageId":"computer","taskId":"file-workspace","title":"教师自编教材","markdown":"保留原文"},
    {"id":"file-workspace-verify","stageId":"computer","taskId":"file-workspace","title":"已撤下的课程"}
  ]
}`

func TestBaselineMigrationRespectsTeacherChanges(t *testing.T) {
	for _, tc := range []struct {
		name                   string
		customTask, reservedID bool
	}{
		{"builtin", false, false}, {"edited task", true, false}, {"new ID already drafted", false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := t.Context()
			db := testHierarchyDB(t, "server.db")
			must := func(err error) {
				t.Helper()
				if err != nil {
					t.Fatal(err)
				}
			}
			must(migrate(ctx, db, "content_server_migrations", []migration{{version: 1, script: serverMigration}, {version: 2, apply: migrateHierarchy}}))
			store := &Store{db: db}
			must(store.Import(ctx, []byte(oldWorkspace)))
			_, err := store.Publish(ctx)
			must(err)
			const id = "file-workspace"
			original, err := store.Snapshot(ctx, id, 1)
			must(err)
			if tc.customTask {
				edited := original
				edited.Title = "本班专用任务"
				must(store.SaveDraft(ctx, "tasks", edited))
			}
			must(store.RemoveDraft(ctx, "courses", "file-workspace-verify"))
			before, err := store.Publish(ctx)
			must(err)
			pending := Record{ID: "computer-course", StageID: "computer", TaskID: id, Title: "备课中", Markdown: "尚未公开"}
			if tc.reservedID {
				pending.ID = "first-github"
			}
			must(store.SaveDraft(ctx, "courses", pending))

			upgraded, err := NewStore(ctx, db)
			must(err)
			batch, err := upgraded.Sync(ctx, 0)
			must(err)
			live := overlay(batch, Batch{})
			if live["courses"]["computer-course"].Markdown != "保留原文" || live["courses"]["file-workspace-verify"].ID != "" {
				t.Fatal("edited course changed or unpublished course restored")
			}
			_, added := live["courses"]["first-github"]
			if added != (!tc.customTask && !tc.reservedID) {
				t.Fatalf("unexpected first-github insertion: %v", added)
			}
			task := live["tasks"][id]
			if tc.customTask {
				if task.Title != "本班专用任务" || task.RuleVersion != 1 || batch.ToVersion != before.ToVersion {
					t.Fatal("custom task or its children changed")
				}
			} else if task.RuleVersion != 2 || sameJSON(task.Rule, original.Rule) || batch.ToVersion != before.ToVersion+1 {
				t.Fatal("old built-in rules should upgrade in one release")
			}
			frozen, err := upgraded.Snapshot(ctx, id, 1)
			must(err)
			if !sameJSON(frozen, original) {
				t.Fatal("historical snapshot changed")
			}

			reopened, err := NewStore(ctx, db)
			must(err)
			delta, err := reopened.Sync(ctx, batch.ToVersion)
			must(err)
			if delta.ToVersion != batch.ToVersion || len(delta.Upserts)+len(delta.DeletedIDs) != 0 {
				t.Fatal("reopening published another release")
			}
			drafts, err := reopened.Drafts(ctx)
			must(err)
			if !sameJSON(drafts.Upserts["courses"], []Record{pending}) {
				t.Fatal("pending draft was lost or rewritten")
			}
		})
	}
}
