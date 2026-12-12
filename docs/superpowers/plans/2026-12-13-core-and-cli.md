# Ядро и неинтерактивный CLI — план реализации

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Go-ядро, которое читает сессии Claude Code и безопасно выполняет rename / delete / delete-with-data / move / restore, плюс CLI `csm` с неинтерактивными командами поверх него.

**Architecture:** Пакеты `core/*` знают всё о формате Claude Code и не зависят от UI. Каждая изменяющая операция — `Plan(...)` → `Apply(plan, consent)`; бэкап делается внутри `Apply`. `cmd/csm` — тонкий слой на cobra. TUI, GUI и релизы — следующие планы.

**Tech Stack:** Go 1.27, `github.com/spf13/cobra`, стандартная библиотека (`encoding/json`, `os`, `path/filepath`), `golang.org/x/sys` для Windows trash.

**Spec:** `docs/superpowers/specs/2026-12-12-session-manager-design.md`

## Global Constraints

- Модуль: `github.com/alexleyn/csm`. Имя продукта — только из `internal/appname.Name = "csm"` (рабочее имя, §15 спеки).
- `CONFIG_DIR` = `$CLAUDE_CONFIG_DIR`, иначе `~/.claude`. Глобальный файл = `~/.claude.json` (в домашней папке, не внутри `CONFIG_DIR`); если задан `CLAUDE_CONFIG_DIR` — `$CLAUDE_CONFIG_DIR/.claude.json`.
- Папка инструмента: `os.UserConfigDir()/csm/` (`backups/`, `cache/`).
- Неизвестные строки jsonl и неизвестные ключи JSON сохраняются; в изменяемых строках jsonl меняется только целевое поле, остальные строки — байт-в-байт.
- Запись файлов — во временный файл в той же папке + `os.Rename`.
- Безвозвратного удаления папки проекта нет: только корзина ОС; если корзина недоступна — операция отменяется.
- Бэкапы хранятся 30 дней.
- `cleanupPeriodDays` — целое ≥ 1; `desktopSessionCleanupPeriodDays` — целое ≥ 0, только пользовательский уровень; `fileCheckpointingEnabled` — bool.
- Все тесты работают на фейковом `CONFIG_DIR` во `t.TempDir()`; ни один тест не трогает реальный `~/.claude`.

## Review Focus

1. Обрыв последней строки jsonl (Claude Code пишет прямо сейчас) или битая строка в середине — сканирование не падает, строка пропускается при чтении и сохраняется байт-в-байт при перезаписи. Тест — Task 2.
2. Граница пути при сравнении префиксов: `/a/foo` не должен совпадать с `/a/foobar`; пути с пробелами и юникодом; Windows-разделители. Тест — Task 1 (`IsUnder`) и Task 9.
3. Строки jsonl длиннее 64 KB (большие tool results, base64-картинки) — чтение и перезапись не должны падать на `bufio.Scanner: token too long`. Тест — Task 2.
4. Сессия без единой строки с `cwd` — корень неизвестен; доступно только «удалить из Claude», остальное заблокировано с причиной. Тест — Task 3 и Task 7.
5. Симлинки (`/tmp` → `/private/tmp` на macOS): проверки опасных путей и «назначение внутри источника» делаются по `filepath.EvalSymlinks`. Тест — Task 5 и Task 9.

---

## File Structure

```
go.mod
internal/appname/appname.go           — Name, ToolDir()
core/paths/paths.go                   — Config (ConfigDir, GlobalJSON, ProjectsDir…), EncodeProjectDir, IsUnder
core/testfix/testfix.go               — построитель фейкового CONFIG_DIR для тестов
core/transcript/read.go               — ReadMeta: метаданные из .jsonl
core/transcript/rewrite.go            — AppendCustomTitle, RewriteCwdPrefix
core/session/session.go               — Session, Scan
core/session/running.go               — RunningSessions
core/session/cache.go                 — кеш метаданных
core/session/sort.go                  — SortBy
core/sharedfile/sharedfile.go         — GuardedRewrite
core/sharedfile/history.go            — RemoveSessions, RewriteProjectPrefix для history.jsonl
core/sharedfile/globaljson.go         — RenameProjectKeys для ~/.claude.json
core/safety/safety.go                 — ProtectedReason
core/backup/backup.go                 — Create, List, Load, Prune
core/trash/trash.go (+ _darwin/_linux/_windows) — MoveToTrash
core/ops/plan.go                      — общие типы Plan, Blocker, Consent
core/ops/rename.go, delete.go, deletedata.go, move.go, restore.go
core/settings/settings.go             — Get, Set, CleanupPreview
cmd/csm/main.go + cmd/csm/cmd_*.go    — cobra-команды
```

---

### Task 1: Каркас модуля, пути Claude Code, фейковый CONFIG_DIR

**Files:**
- Create: `go.mod`, `.gitignore` (добавить `.remember/`), `internal/appname/appname.go`, `core/paths/paths.go`, `core/paths/paths_test.go`, `core/testfix/testfix.go`

**Interfaces:**
- Produces:
  - `appname.Name = "csm"`; `appname.ToolDir() (string, error)` → `os.UserConfigDir()/csm`
  - `type paths.Config struct { ConfigDir, GlobalJSON string }` с методами `ProjectsDir()`, `FileHistoryDir()`, `SessionEnvDir()`, `SessionsDir()`, `HistoryFile()`, `SettingsFile() string`
  - `paths.Detect() (Config, error)` — по правилам из Global Constraints
  - `paths.EncodeProjectDir(abs string) (string, error)` — каждый символ не из `[A-Za-z0-9]` → `-`; если результат длиннее 200 символов — ошибка `ErrPathTooLong`
  - `paths.IsUnder(child, parent string) bool` — true если равен или вложен, по границе сегмента; на Windows без учёта регистра
  - `testfix.New(t) *Fix` с методами `Fix.Config() paths.Config`, `Fix.AddSession(root string, opts SessionOpts) (id string)`, `Fix.AddRunning(pid int, id, cwd string)`, `Fix.WriteHistory(lines ...string)`, `Fix.WriteGlobalJSON(s string)`, `Fix.ProjectRoot(name string) string` (создаёт реальную папку проекта во временной папке). `SessionOpts{Title, AITitle string; Models []string; Cwds []string; Start, End time.Time; WithSubagent, WithFileHistory, WithMemory, NoCwd bool; ExtraLines []string}`

- [ ] **Step 1: Write the failing tests** — `TestEncodeProjectDir`: `"/Users/a/git/claude-session-manager"` → `"-Users-a-git-claude-session-manager"`; `"/var/folders/6m/p0g_n8/T"` → `"-var-folders-6m-p0g-n8-T"`; `` `C:\Users\a\my proj` `` → `"C--Users-a-my-proj"`; 201-символьный результат → `ErrPathTooLong`. `TestIsUnder`: (`/a/foo`,`/a/foo`)=true, (`/a/foo/bar`,`/a/foo`)=true, (`/a/foobar`,`/a/foo`)=false, (`/a/f o/ü`,`/a/f o`)=true. `TestDetect`: с `CLAUDE_CONFIG_DIR=/x` → `ConfigDir=/x`, `GlobalJSON=/x/.claude.json`; без — `~/.claude` и `~/.claude.json`.
- [ ] **Step 2: Run** `go test ./core/paths/` — Expected: FAIL (не компилируется).
- [ ] **Step 3: Implement** `go mod init github.com/alexleyn/csm`, `appname`, `paths`, `testfix`. `testfix.AddSession` пишет реалистичные строки: `custom-title`/`ai-title` при заданных, строки `user`/`assistant` с `cwd`, `timestamp` (RFC3339 ms), `sessionId`, `message.model`; папку в `projects/` называет через `EncodeProjectDir(root)`.
- [ ] **Step 4: Run** `go test ./core/...` — Expected: PASS.
- [ ] **Step 5: Commit** — `git init` (если ещё нет), `git add -A && git commit -m "feat: module skeleton, Claude Code paths, test fixtures"`.

---

### Task 2: Чтение и перезапись транскрипта

**Files:**
- Create: `core/internal/orderedjson/orderedjson.go` (+ `_test.go`), `core/transcript/read.go`, `core/transcript/rewrite.go`, `core/transcript/transcript_test.go`

**Interfaces:**
- Consumes: `testfix`
- Produces:
  - `type transcript.Meta struct { SessionID, CustomTitle, AITitle, FirstPrompt string; Cwds []string /* уникальные, в порядке появления */; Models []string /* без "<synthetic>", в порядке появления */; LastModel string; Created, Modified time.Time; Messages int; GitBranch string; Version string; Recognized bool }`
  - `transcript.ReadMeta(path string) (Meta, error)`
  - `transcript.AppendCustomTitle(path, sessionID, title string) error`
  - `transcript.RewriteCwdPrefix(path, oldRoot, newRoot string) (changed int, err error)`
  - `orderedjson.Decode([]byte) (Object, error)`, `Object.Get(key) (json.RawMessage, bool)`, `Object.Set(key string, v json.RawMessage)`, `Object.RenameKey(old, new string) error`, `orderedjson.Encode(o Object, indent string) []byte` (`indent==""` — компактно, одной строкой)

Правила: строки читаются `bufio.Reader.ReadBytes('\n')` (без лимита длины). Невалидный JSON пропускается при чтении. `Messages` — строки с `type` `user` или `assistant`, без `isMeta: true`. `FirstPrompt` — текст первой `user`-строки без `isMeta`, обрезанный до 120 символов. `CustomTitle`/`AITitle` — из последней строки своего типа. `Recognized` = найдена хотя бы одна строка с `sessionId`. `RewriteCwdPrefix` меняет значение `cwd` только если `paths.IsUnder(cwd, oldRoot)`; изменённая строка перекодируется через `orderedjson` (порядок ключей сохраняется); неизменённые строки и перевод строки в конце файла — байт-в-байт.

- [ ] **Step 1: Write the failing tests**
  - `TestReadMeta_Basic`: сессия с `Title:"translador"`, `AITitle:"x"`, `Models:{"claude-opus-5","<synthetic>","claude-opus-5-5"}`, 3 cwd → `CustomTitle=="translador"`, `Models=={"claude-opus-5","claude-opus-5-5"}`, `LastModel=="claude-opus-5-5"`, `Created/Modified` = первый/последний timestamp.
  - `TestReadMeta_LastTitleWins`: две строки `custom-title` → вторая.
  - `TestReadMeta_TruncatedLastLine`: последняя строка `{"type":"user","cw` без `\n` → без ошибки, `Messages` не учитывает её.
  - `TestReadMeta_LongLine`: строка 5 MB → без ошибки.
  - `TestRewriteCwdPrefix_ByteExact`: файл с cwd `/p/acme`, `/p/acme/admin`, `/p/acmeX`, битой строкой и строкой без cwd; `RewriteCwdPrefix(f,"/p/acme","/q/acme")` → `changed==2`; `/p/acmeX`, битая строка и строка без cwd побайтно равны исходным; в изменённых строках порядок ключей сохранён.
  - `TestAppendCustomTitle`: после вызова `ReadMeta().CustomTitle == "новое"`, исходные байты файла — префикс нового файла.
- [ ] **Step 2: Run** `go test ./core/transcript/` — Expected: FAIL.
- [ ] **Step 3: Implement** функции из Interfaces.
- [ ] **Step 4: Run** `go test ./core/transcript/` — Expected: PASS.
- [ ] **Step 5: Commit** `feat(transcript): read metadata and byte-preserving rewrites`

---

### Task 3: Список сессий

**Files:**
- Create: `core/session/session.go`, `running.go`, `cache.go`, `sort.go`, `session_test.go`

**Interfaces:**
- Consumes: `paths.Config`, `transcript.ReadMeta`, `paths.EncodeProjectDir`
- Produces:
  - `type session.Session struct { ID string; ProjectDir string /* projects/<enc> */; File string; Root string /* "" если неизвестен */; Meta transcript.Meta; Name string; HasGit bool; RootMissing bool; Running bool; PID int; Size int64; TailPaths []string /* существующие: <uuid>/, file-history/<uuid>, session-env/<uuid>, debug/<uuid>.txt */ }`
  - `session.Scan(cfg paths.Config, cacheDir string) ([]Session, error)`
  - `session.RunningSessions(cfg paths.Config) (map[string]int /* sessionID → pid */, error)` — по `sessions/*.json`, PID проверяется на существование процесса
  - `type session.Column int` (константы `ColID, ColName, ColPath, ColModel, ColCreated, ColModified, ColGit, ColSize, ColMessages`), `session.SortBy(s []Session, col Column, desc bool)`
  - `session.FindByPrefix(s []Session, prefix string) (Session, error)` — ошибка если 0 или >1 совпадений

Правила: `Root` = первый `cwd`, у которого `EncodeProjectDir(cwd) == base(ProjectDir)`; если такого нет — первый `cwd`; если `cwd` нет вообще — `""`. `Name` = `CustomTitle` → `AITitle` → `""` (интерфейс покажет `FirstPrompt`). `HasGit` = существует `Root/.git` (файл или папка). `Modified` при нулевом времени = mtime файла. Кеш — JSON-файл `cacheDir/scan.json`: ключ — путь файла, валиден при совпадении size+mtime. Чтение файлов — пул из `runtime.NumCPU()` горутин.

- [ ] **Step 1: Write the failing tests**
  - `TestScan_Columns`: 3 сессии (одна с `.git` в корне, одна с удалённой папкой проекта, одна с `WithSubagent`+`WithFileHistory`) → поля `HasGit`, `RootMissing`, `Size` (включает хвосты), `TailPaths` верны.
  - `TestScan_RootWhenCwdChanges`: cwds `{"/p/app","/p/app/android/src"}` → `Root=="/p/app"`.
  - `TestScan_RootMismatchFallsBackToFirstCwd`: папка `projects/` от `/p/HealthScore`, cwds `{"/p/HealthSxore"}` → `Root=="/p/HealthSxore"`.
  - `TestScan_NoCwd`: `NoCwd:true` → `Root==""`.
  - `TestRunningSessions`: `AddRunning(os.Getpid(), id, …)` → в карте; `AddRunning(999999, …)` → нет.
  - `TestSortBy_DefaultModifiedDesc` и `TestSortBy_Name`.
  - `TestFindByPrefix_Ambiguous`.
  - `BenchmarkScan1000`: 1000 сессий по 200 строк, тёплый кеш; цель — < 2 s (проверить вручную по выводу бенчмарка).
- [ ] **Step 2: Run** `go test ./core/session/` — Expected: FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** `go test ./core/session/ && go test -bench Scan1000 -run ^$ ./core/session/` — Expected: PASS; бенчмарк < 2 s/op.
- [ ] **Step 5: Commit** `feat(session): scan sessions with metadata, running state, cache, sorting`

---

### Task 4: Общие файлы — history.jsonl и ~/.claude.json

**Files:**
- Create: `core/sharedfile/sharedfile.go`, `history.go`, `globaljson.go`, `sharedfile_test.go`

**Interfaces:**
- Produces:
  - `sharedfile.GuardedRewrite(path string, transform func(old []byte) ([]byte, error)) error` — читает, запоминает size+mtime, применяет transform, перед `Rename` проверяет, что size+mtime не изменились; иначе повтор, максимум 5 попыток, затем `ErrConcurrentWrite`. Если файла нет — no-op.
  - `sharedfile.RemoveHistorySessions(path string, ids map[string]bool) (removed []byte /* удалённые строки для бэкапа */, err error)`
  - `sharedfile.RewriteHistoryProject(path string, ids map[string]bool, oldRoot, newRoot string) error` — поле `project` по правилу `IsUnder`, только у строк с этими `sessionId`
  - `sharedfile.RenameProjectKeys(path, oldRoot, newRoot string) (renamed []string, err error)` — ключи `projects` под `oldRoot`; порядок ключей и неизвестные поля сохраняются; вывод — 2 пробела отступа; если новый ключ уже существует — `ErrKeyExists`, файл не меняется
  - `sharedfile.VerifyProjectKeys(path string, want []string) (bool, error)`

- [ ] **Step 1: Write the failing tests**
  - `TestGuardedRewrite_Retry`: transform при первом вызове дописывает строку в файл «со стороны» → вторая попытка успешна, дописанная строка присутствует в результате (transform вызывается на свежем содержимом).
  - `TestGuardedRewrite_GivesUp`: файл меняется при каждой попытке → `ErrConcurrentWrite`, файл не испорчен.
  - `TestRemoveHistorySessions`: 4 строки, 2 с id `A` → в файле 2 строки, `removed` содержит ровно 2 исходные строки байт-в-байт.
  - `TestRewriteHistoryProject`: только строки сессий `A` с project `/p/acme` или `/p/acme/admin` меняются, `/p/acmeX` — нет.
  - `TestRenameProjectKeys`: `{"numStartups":3,"projects":{"/p/acme":{"x":1},"/p/acme/admin":{},"/p/acmeX":{}},"zzz":true}` → ключи `/q/acme`, `/q/acme/admin`, `/p/acmeX` в том же порядке; `numStartups` и `zzz` на местах.
  - `TestRenameProjectKeys_Conflict`: `/q/acme` уже есть → `ErrKeyExists`, байты файла не изменились.
- [ ] **Step 2: Run** `go test ./core/sharedfile/` — Expected: FAIL.
- [ ] **Step 3: Implement** через `orderedjson` из Task 2.
- [ ] **Step 4: Run** `go test ./core/...` — Expected: PASS.
- [ ] **Step 5: Commit** `feat(sharedfile): guarded rewrites of history.jsonl and ~/.claude.json`

---

### Task 5: Защищённые пути

**Files:**
- Create: `core/safety/safety.go`, `safety_test.go`, `safety_darwin.go`, `safety_windows.go`, `safety_linux.go`

**Interfaces:**
- Consumes: `paths.Config`, `paths.IsUnder`
- Produces: `safety.ProtectedReason(path string, cfg paths.Config) string` — `""` если можно удалять/переносить целиком, иначе причина для показа пользователю.

Защищены (сравнение после `filepath.EvalSymlinks` и `filepath.Clean`): корень диска; домашняя папка; системные папки (`/`, `/Users`, `/home`, `/System`, `/Library`, `/usr`, `/etc`, `/var`, `/private`, `/Applications`, `/opt`; Windows: `%WINDIR%`, `%ProgramFiles%`, `%ProgramFiles(x86)%`, `%ProgramData%`, `C:\Users`); стандартные папки пользователя ровно (не вложенные): Documents, Desktop, Downloads, Pictures, Music, Movies, Videos, Public (Linux — из `xdg-user-dirs`, `~/.config/user-dirs.dirs`; Windows — `SHGetKnownFolderPath`); корни облачных папок: `~/Library/Mobile Documents/com~apple~CloudDocs`, `~/Library/CloudStorage/*`, `~/Dropbox`, `~/OneDrive*`, `~/Google Drive`; любой предок `cfg.ConfigDir`. Вложенные в системные папки пути защищены (например `/usr/local/x`), но `/var/folders/...` и `/private/var/folders/...` (временные папки) — нет.

- [ ] **Step 1: Write the failing tests** (`t.Setenv("HOME", tmp)` с созданными внутри папками): `$HOME` → не пусто; `$HOME/Documents` → не пусто; `$HOME/Documents/proj` → `""`; `$HOME/Library/CloudStorage/Dropbox` → не пусто; `cfg.ConfigDir`'s родитель → не пусто; `/` → не пусто; симлинк `$HOME/link → $HOME/Documents` → не пусто; `/private/var/folders/x/T/proj` (darwin) → `""`.
- [ ] **Step 2: Run** `go test ./core/safety/` — Expected: FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** — Expected: PASS.
- [ ] **Step 5: Commit** `feat(safety): protected path detection`

---

### Task 6: Бэкапы и корзина

**Files:**
- Create: `core/backup/backup.go`, `backup_test.go`, `core/trash/trash.go`, `trash_darwin.go`, `trash_linux.go`, `trash_windows.go`, `trash_test.go`

**Interfaces:**
- Produces:
  - `type backup.Entry struct { Orig string; Stored string /* относительный путь внутри бэкапа */; IsDir bool }`
  - `type backup.Manifest struct { ID string; Op string /* "delete" | "delete-data" | "move" | "rename" */; Created time.Time; Entries []Entry; HistoryLines []byte; Move *MoveInfo; TrashedRoot string }`, `type backup.MoveInfo struct { OldRoot, NewRoot string; SessionIDs []string }`
  - `backup.Create(toolDir, op string, paths []string) (*Manifest, error)` — копирует файлы/папки, пишет `manifest.json`; `ID` = `20261213-150405-<4 hex>`
  - `(*Manifest).Save(toolDir string) error` — перезаписать manifest после того, как операция дополнила поля
  - `backup.List(toolDir string) ([]Manifest, error)` — новые сверху
  - `backup.Load(toolDir, id string) (*Manifest, error)`
  - `backup.Prune(toolDir string, maxAge time.Duration) error` — вызывается с `30*24*time.Hour`
  - `trash.MoveToTrash(path string) error`; `trash.ErrUnsupported`
  - macOS: `osascript -e 'tell application "Finder" to delete POSIX file "<path>"'` (путь экранировать); Linux: freedesktop Trash spec — `$XDG_DATA_HOME/Trash` для домашнего тома, `<mount>/.Trash-<uid>` для других, `.trashinfo` с `Path` и `DeletionDate`; Windows: `IFileOperation` с `FOF_ALLOWUNDO` через `golang.org/x/sys/windows` (или `SHFileOperationW`). Если не получилось — ошибка, без fallback на удаление.

- [ ] **Step 1: Write the failing tests** — `TestCreateAndLoad` (файл и папка копируются, `Load` возвращает тот же манифест), `TestPrune` (манифест с `Created` 31 день назад удаляется, 29 дней — остаётся), `TestMoveToTrash` (Linux: с `XDG_DATA_HOME=tmp` — папка исчезла, появились `files/<name>` и `info/<name>.trashinfo`; darwin/windows — `t.Skip` если не задан `CSM_TEST_REAL_TRASH=1`).
- [ ] **Step 2: Run** `go test ./core/backup/ ./core/trash/` — Expected: FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** — Expected: PASS.
- [ ] **Step 5: Commit** `feat: backups with manifest and OS trash`

---

### Task 7: Операции — общий каркас, переименование, удаление из Claude

**Files:**
- Create: `core/ops/plan.go`, `rename.go`, `delete.go`, `ops_test.go`

**Interfaces:**
- Consumes: `session.Session`, `session.Scan`, `transcript.AppendCustomTitle`, `sharedfile.RemoveHistorySessions`, `backup.*`
- Produces:
  - `type ops.Env struct { Cfg paths.Config; ToolDir string; Sessions []session.Session }`
  - `type ops.Blocker struct { SessionID string; Reason string }`
  - `type ops.Affected struct { Session session.Session; NewRoot string /* для move */; Locked bool /* выбранная сессия */ }`
  - `type ops.Plan struct { Op string; Target session.Session; Root string; NewRoot string; Affected []Affected; Blockers []Blocker; Warnings []string; MemoryDeletable bool /* удаляется последняя сессия проекта */; Remove []string /* файлы Claude */ }`
  - `type ops.Consent struct { Sessions map[string]bool; IncludeMemory bool }`
  - `ops.ErrBlocked`, `ops.ErrConsentMissing` (несёт список неотмеченных id)
  - `ops.PlanRename(env Env, id, name string) (Plan, error)`, `ops.ApplyRename(env Env, p Plan, name string) error`
  - `ops.PlanDelete(env Env, ids []string) (Plan, error)`, `ops.ApplyDelete(env Env, p Plan, c Consent) (*backup.Manifest, error)`
  - `ops.CommonBlockers(env Env, s []session.Session) []Blocker` — запущенные сессии, `!Meta.Recognized`

Правила удаления: `Remove` = `.jsonl` + `TailPaths`; если после удаления в `ProjectDir` не остаётся `.jsonl` — `MemoryDeletable = true`, и при `IncludeMemory` добавляется `ProjectDir` целиком (папка удаляется только если в ней не осталось ничего кроме `memory/`). Порядок `Apply`: бэкап (`Remove` + `history.jsonl`-строки через `HistoryLines`) → удаление файлов → `RemoveHistorySessions`. Пустое или из одних пробелов имя — блокер.

- [ ] **Step 1: Write the failing tests** — `TestRename` (после `Apply` `Scan` возвращает новое имя), `TestRename_Empty` (блокер), `TestRename_Running` (блокер), `TestDelete_RemovesTails` (`.jsonl`, `<uuid>/`, `file-history/<uuid>` удалены, папка проекта на диске цела, строки `history.jsonl` этой сессии исчезли, бэкап содержит всё удалённое), `TestDelete_LastSessionKeepsMemoryByDefault`, `TestDelete_LastSessionWithMemory`, `TestDelete_NotLastSession_MemoryNotDeletable`, `TestDelete_NoCwdAllowed` (сессия с `Root==""` удаляется без блокеров).
- [ ] **Step 2: Run** `go test ./core/ops/` — Expected: FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** — Expected: PASS.
- [ ] **Step 5: Commit** `feat(ops): plan/apply framework, rename, delete from Claude`

---

### Task 8: Удаление с данными

**Files:**
- Create: `core/ops/deletedata.go`; Modify: `core/ops/ops_test.go`

**Interfaces:**
- Consumes: Task 7, `safety.ProtectedReason`, `trash.MoveToTrash`
- Produces: `ops.PlanDeleteWithData(env Env, id string) (Plan, error)`, `ops.ApplyDeleteWithData(env Env, p Plan, c Consent) (*backup.Manifest, error)`; `ops.AffectedUnder(env Env, root string) []session.Session` (все сессии с `IsUnder(s.Root, root)`)

Блокеры: `Root==""`; `RootMissing` (причина: «папки нет — используйте удаление из Claude»); `ProtectedReason != ""`; любая затронутая сессия запущена. `Apply`: если не все `Affected` отмечены в `Consent.Sessions` → `ErrConsentMissing`; бэкап файлов Claude всех затронутых → `trash.MoveToTrash(Root)` (при ошибке — стоп, файлы Claude не тронуты) → удаление как в Task 7 для всех затронутых; `Manifest.TrashedRoot = Root`.

- [ ] **Step 1: Write the failing tests** (`trash` подменяется через переменную пакета `ops.moveToTrash = trash.MoveToTrash`) — `TestDeleteData_IncludesNested` (сессии в `/p/acme` и `/p/acme/admin` в `Affected`, `/p/acmeX` — нет), `TestDeleteData_ConsentMissing` (не отмечена одна → `ErrConsentMissing`, ничего не удалено), `TestDeleteData_TrashFails` (ошибка корзины → файлы Claude целы), `TestDeleteData_Protected` (корень = `$HOME/Documents` → блокер), `TestDeleteData_RootMissing`, `TestDeleteData_NestedRunning` (запущена вложенная → блокер).
- [ ] **Step 2: Run** — Expected: FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** — Expected: PASS.
- [ ] **Step 5: Commit** `feat(ops): delete with data via OS trash`

---

### Task 9: Перенос

**Files:**
- Create: `core/ops/move.go`, `core/ops/move_test.go`

**Interfaces:**
- Consumes: Task 7–8, `transcript.RewriteCwdPrefix`, `sharedfile.RewriteHistoryProject`, `sharedfile.RenameProjectKeys`, `sharedfile.VerifyProjectKeys`, `paths.EncodeProjectDir`
- Produces:
  - `ops.PlanMove(env Env, id, newRoot string) (Plan, error)`
  - `ops.PlanMoveInto(env Env, ids []string, parent string) ([]Plan, error)` — по одному плану на верхний корень; `newRoot = parent/base(root)`
  - `ops.ApplyMove(env Env, p Plan, c Consent) (*backup.Manifest, error)`

Блокеры: `Root==""`; `RootMissing`; `newRoot` существует; `IsUnder(newRoot, Root)` (после `EvalSymlinks` родителя `newRoot`); `ProtectedReason(Root)`; `EncodeProjectDir(newRoot*)` → `ErrPathTooLong`; любая затронутая запущена. Предупреждение (не блокер): `Root/.git` — файл, или существует `Root/.git/worktrees` → «будет выполнен git worktree repair»; всегда — «снимки /rewind до переноса могут не восстановиться».

Порядок `Apply` (журнал выполненных шагов; при ошибке — откат выполненных шагов в обратном порядке):
1. `ErrConsentMissing`, если не все отмечены. Бэкап: все `.jsonl` затронутых (включая `subagents/*.jsonl`), `history.jsonl`, `GlobalJSON`. `Manifest.Move = {OldRoot, NewRoot, SessionIDs}`.
2. Папка: `os.Rename(Root, newRoot)`; при `EXDEV` — копирование с сохранением прав и времён, сравнение числа файлов и суммарного размера, затем `trash.MoveToTrash(Root)`.
3. Для каждой затронутой сессии — `RewriteCwdPrefix(Root→newRoot)` в `.jsonl` и `subagents/*.jsonl`.
4. Для каждой папки `projects/<enc(старый корень сессии)>` → `projects/<enc(новый)>`: `Rename`; если целевая есть — перенести файлы по одному, при совпадении имени файла — ошибка (откат).
5. `RewriteHistoryProject`.
6. `RenameProjectKeys`; через 3 секунды `VerifyProjectKeys`; при неудаче — один повтор; если снова нет — `Warnings += "закройте сессии Claude Code и повторите: настройки проекта в ~/.claude.json остались на старом пути"` (операция считается успешной).
7. Если было предупреждение про worktree и `git` в `PATH` — `git -C newRoot worktree repair`; ошибка → предупреждение.

- [ ] **Step 1: Write the failing tests** — `TestMove_Full` (после `Apply`: папка на новом месте; `Scan` даёт `Root` новый у обеих сессий `/p/acme` и `/p/acme/admin`; `projects/<enc новый>` существует, старого нет, `memory/` переехала; `history.jsonl` и `.claude.json` обновлены; строки с текстом, содержащим `/p/acme`, в `message` не изменены), `TestMove_DestExists`, `TestMove_IntoItself`, `TestMove_SymlinkIntoItself` (dest через симлинк на папку внутри источника → блокер), `TestMove_ConsentMissing`, `TestMove_RollbackOnProjectsConflict` (в `projects/<enc новый>` уже лежит файл с тем же именем → ошибка, папка проекта и транскрипты вернулись в исходное состояние побайтно), `TestMove_WorktreeWarning`, `TestMoveInto_NestedRootsCollapsed` (`/p/acme` и `/p/acme/admin` выбраны → один план), `TestMove_PathWithSpacesAndUnicode` (`/p/мой проект` → `/q/мой проект`).
- [ ] **Step 2: Run** `go test ./core/ops/ -run Move` — Expected: FAIL.
- [ ] **Step 3: Implement.** Задержку проверки вынести в переменную пакета `ops.verifyDelay = 3*time.Second`, в тестах — 0.
- [ ] **Step 4: Run** `go test ./core/...` — Expected: PASS.
- [ ] **Step 5: Commit** `feat(ops): move project with all Claude Code references`

---

### Task 10: Восстановление из бэкапа

**Files:**
- Create: `core/ops/restore.go`, `core/ops/restore_test.go`

**Interfaces:**
- Consumes: `backup.Load`, `backup.List`, `ops.PlanMove`, `ops.ApplyMove`
- Produces: `ops.PlanRestore(env Env, id string) (Plan, error)`, `ops.ApplyRestore(env Env, p Plan) error`

Семантика по `Manifest.Op`:
- `delete`: вернуть `Entries` на `Orig`; дописать `HistoryLines` в конец `history.jsonl` (через `GuardedRewrite`). Блокер — любой `Orig` уже существует.
- `delete-data`: как `delete`; если `TrashedRoot` не существует — предупреждение «достаньте папку <TrashedRoot> из корзины; без неё сессии будут с флагом «папки нет»».
- `move`: `PlanMove` для сессии `Move.SessionIDs[0]` с `newRoot = Move.OldRoot`, согласие на все `Move.SessionIDs`; блокеры — из `PlanMove`.
- `rename`: восстановление не предлагается (имя меняется повторным rename).

- [ ] **Step 1: Write the failing tests** — `TestRestore_Delete` (после delete+restore `Scan` совпадает с исходным по ID/Name/Root, `history.jsonl` содержит строки), `TestRestore_DeleteData_FolderStillTrashed` (предупреждение), `TestRestore_Move` (после move+restore папка и `Root` на старом месте), `TestRestore_Conflict` (файл уже существует → блокер).
- [ ] **Step 2: Run** — Expected: FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** — Expected: PASS.
- [ ] **Step 5: Commit** `feat(ops): restore from backup`

---

### Task 11: Настройки Claude Code

**Files:**
- Create: `core/settings/settings.go`, `settings_test.go`

**Interfaces:**
- Consumes: `orderedjson`, `session.Session`
- Produces:
  - `type settings.Scope int` (`ScopeUser`, `ScopeProject`)
  - `settings.File(cfg paths.Config, scope Scope, projectRoot string) string` — `CONFIG_DIR/settings.json` или `<root>/.claude/settings.json`
  - `settings.Get(path, key string) (value any, set bool, err error)`
  - `settings.Set(path, key string, value any, scope Scope) error`
  - `settings.CleanupPreview(sessions []session.Session, days int, now time.Time) (count int, bytes int64)` — сессии с `Meta.Modified` старше `now - days`

Валидация в `Set`: ключ ∈ {`cleanupPeriodDays`, `desktopSessionCleanupPeriodDays`, `fileCheckpointingEnabled`}; `cleanupPeriodDays` — целое ≥ 1; `desktopSessionCleanupPeriodDays` — целое ≥ 0 и только `ScopeUser`; `fileCheckpointingEnabled` — bool. Файл пишется через `GuardedRewrite`, порядок и прочие ключи сохраняются; нет файла — создаётся (с папкой `.claude/` для проекта).

- [ ] **Step 1: Write the failing tests** — `TestSet_PreservesOtherKeys` (`{"model":"x","tui":{"a":1}}` + set → `model`, `tui` на месте, порядок сохранён), `TestSet_Validation` (`cleanupPeriodDays=0` → ошибка; `desktopSessionCleanupPeriodDays` в `ScopeProject` → ошибка; `"abc"` → ошибка), `TestSet_CreatesFile`, `TestCleanupPreview` (3 сессии 10/40/100 дней, days=30 → count 2, bytes = сумма их `Size`).
- [ ] **Step 2: Run** — Expected: FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** — Expected: PASS.
- [ ] **Step 5: Commit** `feat(settings): read/write session retention settings with preview`

---

### Task 12: CLI `csm`

**Files:**
- Create: `cmd/csm/main.go`, `cmd_list.go`, `cmd_show.go`, `cmd_rename.go`, `cmd_rm.go`, `cmd_mv.go`, `cmd_open.go`, `cmd_config.go`, `cmd_restore.go`, `cli_test.go`

**Interfaces:**
- Consumes: всё из `core/*`
- Produces: бинарник `csm` с командами из §10.3 спеки:
  ```
  csm list [--sort id|name|path|model|created|modified|git|size|messages] [--asc|--desc] [--filter missing|running] [--json]
  csm show <uid>
  csm rename <uid> <name>
  csm rm <uid>... [--with-data] [--include-memory] [--yes-all-sessions] [--dry-run]
  csm mv <uid> <dest> | csm mv <uid>... --into <parent>   [--yes-all-sessions] [--dry-run]
  csm open <uid>
  csm config get <key> [--project <path>] | csm config set <key> <value> [--project <path>] | csm config preview <days>
  csm restore --list | csm restore <backup-id> [--dry-run]
  ```

Поведение: по умолчанию `list` — `modified` по убыванию; таблица через `text/tabwriter`, uid — 8 символов, путь с `~`; `--json` — массив объектов с полными полями `Session`. Перед выполнением изменяющей команды печатается план (затронутые сессии, предупреждения). Блокеры → печать причин, код выхода 2. Есть затронутые сессии кроме выбранной и нет `--yes-all-sessions` → печать списка, код 3. Без `--dry-run` и без `--yes-all-sessions` при наличии только выбранной сессии — запрос `[y/N]` в TTY; не-TTY без `--yes` (`-y`) → код 4. `open` — `exec` `claude --resume <id>` с рабочей папкой `Root` (stdin/stdout/stderr наследуются). При старте любой команды — `backup.Prune(toolDir, 30 дней)`. `CLAUDE_CONFIG_DIR` уважается через `paths.Detect`.

- [ ] **Step 1: Write the failing tests** — запуск `rootCmd` в процессе с `CLAUDE_CONFIG_DIR` на `testfix`: `TestList_DefaultSort` (первая строка — самая свежая), `TestList_JSON` (валидный JSON, 3 элемента), `TestRm_OthersWithoutFlag_Exit3`, `TestRm_DryRun_NoChanges`, `TestMv_Blocked_Exit2`, `TestConfigSet_Invalid`, `TestRestoreList`.
- [ ] **Step 2: Run** `go test ./cmd/csm/` — Expected: FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** `go test ./... && go vet ./... && go build -o bin/csm ./cmd/csm` — Expected: PASS, бинарник собран.
- [ ] **Step 5: Commit** `feat(cli): csm non-interactive commands`

---

### Task 13: Приёмка на реальных данных (macOS)

**Files:** нет новых (заметки — в описание коммита/PR).

- [ ] **Step 1:** Сделать копию: `cp -R ~/.claude /tmp/csm-accept/claude && cp ~/.claude.json /tmp/csm-accept/claude/.claude.json`. Далее все команды — с `CLAUDE_CONFIG_DIR=/tmp/csm-accept/claude`.
- [ ] **Step 2:** `bin/csm list | head -20` и `bin/csm list --filter missing | wc -l` — Expected: список строится < 2 s (`time`), имена из `/rename` видны, сессии из `/private/var/folders/...` помечены как «папки нет».
- [ ] **Step 3:** `bin/csm list --json > /tmp/csm-accept/list.json` и сравнить число сессий с `ls /tmp/csm-accept/claude/projects/*/*.jsonl | wc -l` — Expected: совпадает.
- [ ] **Step 4:** Создать тестовый проект `~/csm-accept-proj` (`git init`), в нём запустить `claude`, написать одно сообщение, выйти. В реальном `~/.claude` (не копии): `bin/csm mv <id> ~/csm-accept-moved` → затем `cd ~/csm-accept-moved && claude --resume <id>` — Expected: сессия открывается с историей. Затем `bin/csm restore <backup-id>` → сессия снова в `~/csm-accept-proj`, `claude --resume` работает.
- [ ] **Step 5:** `bin/csm rm <id> --with-data` → папка в Корзине, `bin/csm list` её не показывает. Достать из Корзины, `bin/csm restore <backup-id>` → сессия вернулась.
- [ ] **Step 6:** `bin/csm config preview 7` — Expected: количество и размер правдоподобны. Удалить `/tmp/csm-accept`.
- [ ] **Step 7: Commit** — только если в ходе приёмки были исправления: `fix: …` с тестом на найденный случай.
