#!/usr/bin/env python3
"""Test của skill_trigger.py. Chạy: python3 .claude/hooks/skill_trigger_test.py

Phần lớn test chạy script như Claude Code chạy (JSON vào stdin, JSON ra
stdout), với thư mục tạm riêng để không đụng trạng thái của phiên thật.
"""

import json
import os
import re
import subprocess
import sys
import tempfile
import unittest
from pathlib import Path

sys.dont_write_bytecode = True  # Không để lại __pycache__ trong .claude/.
HERE = Path(__file__).resolve().parent
ROOT = HERE.parent.parent
sys.path.insert(0, str(HERE))
import skill_trigger  # noqa: E402  (phải thêm đường dẫn trước)

SKILLS = ROOT / ".agents/skills"


class HookTest(unittest.TestCase):
    """Chạy script qua tiến trình con và xem nó nhắc skill nào."""

    def setUp(self):
        """Tạo thư mục tạm riêng cho mỗi test, để trạng thái không lẫn nhau."""
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        self.tmp = tmp.name

    def run_hook(self, stdin):
        """Chạy script với stdin là chuỗi cho trước, trả kết quả tiến trình."""
        env = {**os.environ, "TMPDIR": self.tmp}
        return subprocess.run([sys.executable, "-I", HERE / "skill_trigger.py"], input=stdin,
                              capture_output=True, text=True, env=env, timeout=10)

    def fire(self, tool, tool_input=None, event="PreToolUse", session="s1", **extra):
        """Gửi một sự kiện, trả danh sách skill được nhắc (rỗng nếu im lặng).

        Tham số: tool và tool_input như Claude Code gửi; event là tên sự kiện;
        session là session_id; extra là trường thêm như agent_id.
        """
        out = self.run_hook(json.dumps({"hook_event_name": event, "session_id": session, "tool_name": tool,
                                        "tool_input": tool_input or {}, **extra}))
        self.assertEqual((out.returncode, out.stderr), (0, ""))
        if not out.stdout:
            return []
        hook = json.loads(out.stdout)["hookSpecificOutput"]
        self.assertEqual(hook["hookEventName"], event)
        listed = re.search(r"trong phiên này: ([\w, -]+)\.", hook["additionalContext"])
        return listed.group(1).split(", ")

    def edit(self, rel, new, **extra):
        """Giả một lần Edit đổi "x" thành new ở tệp rel của repo."""
        return self.fire("Edit", {"file_path": str(ROOT / rel), "old_string": "x", "new_string": new}, **extra)

    def test_areas(self):
        """Mỗi vùng code nhắc đúng bộ skill của nó."""
        cases = [
            ("internal/dlq/a.go", "rows, err := db.QueryContext(ctx, q)", ["golang-error-handling", "golang-database"]),
            ("internal/dlq/a.go", "go func() { ch <- 1 }()", ["golang-concurrency"]),
            ("internal/dlq/a.go", "return status.Error(codes.NotFound, m)", ["golang-grpc"]),
            ("internal/dlq/a.go", "cfg := &tls.Config{}", ["golang-security"]),
            ("internal/dlq/a.go", "c := prometheus.NewCounter(o)", ["golang-observability"]),
            ("internal/platform/mtls/a.go", "return x", ["golang-security"]),
            ("internal/eventsearch/a.go", 'q := "SELECT 1"', ["golang-database"]),
            ("internal/eventsearch/a.go", "t := eventstorecontract.Table", ["clickhouse-best-practices"]),
            ("internal/dlq/a_test.go", "require.NoError(t, err)", ["golang-testing"]),
            ("internal/agentmanagement/migrations/00020_x.sql", "ALTER TABLE t", ["database-migrations"]),
            ("proto/edr/x.proto", "string a = 1;", ["golang-grpc", "change-impact"]),
            ("internal/contract/rawcontract/a.go", "const A = 1", ["change-impact"]),
            ("deploy/vector/event-sink.vrl", ".a = 1", ["change-impact"]),
            ("deploy/clickhouse/migrations/00002_x.sql", "ALTER", ["clickhouse-best-practices", "change-impact"]),
            ("deploy/prometheus/prometheus.yaml", "job", ["golang-observability"]),
            ("web/console/src/pages/a.tsx", "<div>", ["frontend-a11y"]),
            # Không thuộc vùng nào.
            ("internal/dlq/a.go", "const A = 1", []),
            ("internal/dlq/a.go", "a := 1 // token đọc từ ClickHouse, err", []),
            ("gen/edr/a.pb.go", "err := grpc.Invoke()", []),
            ("lab/mtls/main.go", "tls.Config{}", []),
            ("web/console/src/api.ts", "fetch", []),
            ("docs/adr/0001-x.md", "token", []),
        ]
        for i, (rel, text, want) in enumerate(cases):
            with self.subTest(rel=rel, text=text):
                self.assertEqual(self.edit(rel, text, session=f"area-{i}"), want)

    def test_once_per_session_and_agent(self):
        """Mỗi skill nhắc một lần cho mỗi phiên, và một lần cho mỗi subagent."""
        self.assertEqual(self.edit("a_test.go", "x"), ["golang-testing"])
        self.assertEqual(self.edit("b_test.go", "x"), [])
        self.assertEqual(self.edit("a_test.go", "x", agent_id="sub"), ["golang-testing"])
        self.assertEqual(self.edit("a_test.go", "x", session="s2"), ["golang-testing"])

    def test_loaded_skill_is_not_repeated(self):
        """Skill đã nạp bằng công cụ Skill thì không nhắc nữa."""
        self.assertEqual(self.fire("Skill", {"skill": "golang-testing"}), [])
        self.assertEqual(self.fire("Skill", {"skill": "../../x"}), [])
        self.assertEqual(self.edit("a_test.go", "x"), [])

    def test_compaction_resets(self):
        """Sau khi nén hội thoại, nhắc lại từ đầu."""
        self.edit("a_test.go", "x")
        self.fire("", event="SessionStart", source="compact")
        self.assertEqual(self.edit("a_test.go", "x"), ["golang-testing"])

    def test_write_and_multiedit(self):
        """Đọc đúng trường chữ của Write và MultiEdit."""
        path = str(ROOT / "internal/dlq/a.go")
        self.assertEqual(self.fire("Write", {"file_path": path, "content": "var m sync.Mutex"}), ["golang-concurrency"])
        self.assertEqual(self.fire("MultiEdit", {"file_path": path, "edits": [{"old_string": "a", "new_string": "tx.BeginTx(c)"}]}),
                         ["golang-database"])

    def test_bash(self):
        """Lệnh Bash: xét dòng bị đổi; tệp không kèm diff thì đọc cả tệp."""
        def diff(**d):
            return self.fire("Bash", {"command": "sed"}, event="PostToolUse", tool_response={"stdout": "", "bashEditDiff": d})
        a, b = str(ROOT / "internal/dlq/a.go"), str(ROOT / "internal/platform/postgres/postgres.go")
        hunk = {"lines": [" var m sync.Mutex", "+x := grpc.NewServer()"]}
        self.assertEqual(diff(changedFiles=[a], files=[{"filePath": a, "hunks": [hunk]}]), ["golang-grpc"])
        self.assertEqual(diff(changedFiles=[b]), ["golang-error-handling", "golang-database"])
        self.assertEqual(diff(changedFiles=[str(ROOT / "internal/dlq/da_xoa_test.go")]), ["golang-testing"])
        self.assertEqual(diff(skipped=True), [])
        self.assertEqual(self.fire("Bash", {"command": "ls"}, event="PostToolUse", tool_response="ok"), [])

    def test_worktree_and_outside(self):
        """Nhận git worktree theo .git của chính nó; bỏ qua tệp ngoài repo."""
        tree = Path(self.tmp) / "wt"
        (tree / ".agents/skills").mkdir(parents=True)
        (tree / ".git").write_text("gitdir: /khac\n")
        self.assertEqual(self.fire("Write", {"file_path": str(tree / "moi/a_test.go"), "content": ""}), ["golang-testing"])
        self.assertEqual(self.fire("Write", {"file_path": self.tmp + "/a_test.go", "content": ""}, session="s3"), [])

    def test_never_blocks(self):
        """Dữ liệu vào hỏng: mã thoát khác 2, vì 2 nghĩa là chặn lần sửa."""
        self.assertEqual(self.run_hook("không phải json").returncode, 1)
        self.assertEqual(self.run_hook("{}").returncode, 0)


class ConsistencyTest(unittest.TestCase):
    """RULES, thư mục skill, symlink và bảng trong AGENTS.md phải khớp nhau."""

    names = {rule[0] for rule in skill_trigger.RULES}

    def test_skill_folders(self):
        """Mỗi skill trong RULES có thư mục, và ngược lại; tên trong tệp khớp."""
        folders = {p.parent.name for p in SKILLS.glob("*/SKILL.md")}
        self.assertEqual(folders, self.names)
        for name in folders:
            self.assertIn(f"\nname: {name}\n", (SKILLS / name / "SKILL.md").read_text(encoding="utf-8"))

    def test_claude_symlinks(self):
        """.claude/skills trỏ tới đúng thư mục trong .agents/skills."""
        links = {p.name: p.resolve() for p in (ROOT / ".claude/skills").iterdir()}
        self.assertEqual(links, {name: (SKILLS / name).resolve() for name in self.names})

    def test_agents_md_table(self):
        """Bảng "Skills by code area" nêu đủ và chỉ nêu các skill trong RULES."""
        section = (ROOT / "AGENTS.md").read_text(encoding="utf-8").split("### Skills by code area")[1].split("\n### ")[0]
        rows = [line.split("|") for line in section.splitlines() if line.startswith("|")][2:]
        self.assertEqual({s for row in rows for s in re.findall(r"`([\w-]+)`", row[-2])}, self.names)


if __name__ == "__main__":
    unittest.main()
