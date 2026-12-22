#!/usr/bin/env python3
"""Hook của Claude Code: nhắc nạp skill đúng với vùng code vừa sửa.

Claude tự chọn skill theo mô tả, nên có lúc sửa code mà quên nạp. Hook này là
lưới an toàn: khi một lần sửa chạm vùng có trong RULES và phiên chưa nạp skill
của vùng đó, nó gửi cho Claude một dòng nêu tên skill, ngay cạnh kết quả của
lần sửa.

Ba sự kiện gọi script này (.claude/settings.json), dữ liệu vào là JSON ở stdin:
  - PreToolUse với Edit, Write, MultiEdit: xét tệp và đoạn chữ sắp sửa.
    PreToolUse với Skill: ghi nhận skill đã nạp, để không nhắc thừa.
  - PostToolUse với Bash: xét các tệp mà lệnh vừa đổi (sed, heredoc, script).
  - SessionStart sau khi nén hoặc xoá hội thoại: quên những gì đã nhắc, vì nội
    dung skill có thể không còn trong ngữ cảnh.

Hook không bao giờ chặn việc sửa: luôn thoát 0, trừ khi chính nó lỗi (thoát 1,
Claude Code hiện thông báo và vẫn sửa tiếp).

Thêm hay đổi vùng: sửa RULES, sửa bảng "Skills by code area" trong AGENTS.md,
rồi chạy python3 .claude/hooks/skill_trigger_test.py.
"""

import json
import os
import re
import shutil
import sys
import tempfile
from pathlib import Path

# Tệp Go viết tay, không tính test. Ba skill dùng mẫu này không xét _test.go:
# test nào cũng có err và token giả, nên xét thì lần nào cũng nhắc.
GO_CODE = r"(?<!_test)\.go$"

# Mỗi dòng: (tên skill, mẫu đường dẫn, mẫu nội dung).
#   - Đường dẫn tính từ gốc repo.
#   - Mẫu nội dung so với đoạn chữ được sửa, đã bỏ chú thích Go. None nghĩa là
#     chỉ cần đúng đường dẫn.
# Một skill có thể có nhiều dòng; khớp một dòng là đủ.
RULES = [
    ("golang-testing", r"_test\.go$", None),
    ("golang-error-handling", GO_CODE, r"\berr\b|\berrors\.|\bpanic\(|\brecover\(\)"),
    ("golang-concurrency", r"\.go$",
     r"\bgo (func\b|[\w.]+\()|\bchan\b|<-|\bselect \{|\bsync\.[A-Z]|\batomic\.[A-Z]|\.Go\(func"
     r"|\btime\.(New(Timer|Ticker)|After|AfterFunc|Tick)\(|\.Poll(Fetches|Records)\("),
    ("golang-database", r"\.go$",
     r"\bsql\.[A-Z]|\bpgconn\.|\b(Query|QueryRow|Exec|Prepare)Context\(|\bBeginTx\("
     r"|\bSELECT\b|\bINSERT INTO\b|\bDELETE FROM\b|\bUPDATE\s+\w+\s+SET\b"),
    ("golang-grpc", r"^proto/.*\.proto$", None),
    ("golang-grpc", r"\.go$",
     r"\bgrpc\.[A-Z]|\bstatus\.[A-Z]|\bcodes\.[A-Z]|\brpcerr\.|\bbufconn\.|\bmetadata\.[A-Z]|\.SendMsg\("),
    ("golang-security", r"^internal/(identityaccess|platform/(mtls|storetls))/.*" + GO_CODE, None),
    ("golang-security", GO_CODE,
     r"\b(tls|x509|pkix|hmac|subtle|ecdsa|ed25519|rsa|aes|cipher|argon2|pem)\.[A-Z]|\brand\.(Read|Text|Int)\b"
     r"|\bhttp\.(SetCookie|Cookie|MaxBytesReader)\b|\bexec\.Command|\bclear\("
     r"|(?i:password|passwd|secret|token|credential|csrf|authoriz)"),
    ("golang-observability", r"^deploy/prometheus/|^internal/platform/(tracing|logging)/", None),
    ("golang-observability", GO_CODE,
     r"\bprometheus\.[A-Z]|\bpromhttp\.|\botel\.|\btrace\.[A-Z]|\bslog\.New"),
    ("database-migrations", r"^internal/[^/]+/migrations/.*\.sql$", None),
    ("clickhouse-best-practices", r"^deploy/clickhouse/", None),
    ("clickhouse-best-practices", r"\.go$", r"(?i:clickhouse)|\beventstorecontract\."),
    ("change-impact",
     r"^proto/.*\.proto$|^internal/contract/.*" + GO_CODE + r"|^deploy/vector/[^/]+\.(vrl|yaml)$"
     r"|^deploy/clickhouse/migrations/", None),
    ("frontend-a11y", r"^web/console/src/.*\.tsx$", None),
]

# Vùng không nhắc: code sinh, và bài lab học Go. Bài lab không phải code sản
# phẩm và không dùng được các gói internal/ mà skill dẫn tới.
IGNORED = r"^(gen|lab)/"

# Đọc tối đa chừng này byte khi phải đọc cả tệp, để tệp lớn không làm chậm hook.
MAX_READ = 256 * 1024


def repo_path(file_path):
    """Đổi đường dẫn tuyệt đối thành đường dẫn tính từ gốc repo chứa tệp đó.

    Đi ngược lên tới thư mục có .git thay vì lấy CLAUDE_PROJECT_DIR: khi làm
    trong git worktree, biến đó vẫn trỏ về cây làm việc ban đầu.

    Tham số:
      - file_path: đường dẫn tệp do Claude Code đưa; tệp có thể chưa tồn tại.

    Trả None khi tệp nằm ngoài một repo có .agents/skills (tệp tạm, dự án khác).
    """
    path = Path(file_path)
    for parent in path.parents:
        # Trong worktree, .git là tệp chứ không phải thư mục; exists() nhận cả hai.
        if (parent / ".git").exists():
            if (parent / ".agents/skills").is_dir():
                return path.relative_to(parent).as_posix()
            return None
    return None


def match(rel, text):
    """Trả danh sách skill ứng với một tệp, theo thứ tự trong RULES, không trùng.

    Tham số:
      - rel:  đường dẫn từ gốc repo, do repo_path trả về.
      - text: đoạn chữ được sửa trong tệp đó.
    """
    if re.search(IGNORED, rel):
        return []
    if rel.endswith(".go"):
        # Bỏ chú thích: chú thích nhắc "token" hay "ClickHouse" không có nghĩa
        # là code đụng tới chúng.
        text = re.sub(r"//.*", "", text)
    found = []
    for skill, path_re, text_re in RULES:
        if skill not in found and re.search(path_re, rel) and (text_re is None or re.search(text_re, text)):
            found.append(skill)
    return found


def edits(event):
    """Rút các cặp (đường dẫn tuyệt đối, đoạn chữ được sửa) từ dữ liệu của hook.

    Tham số:
      - event: JSON Claude Code gửi vào, đã giải mã.
    """
    tool_input = event.get("tool_input") or {}
    if event.get("tool_name") != "Bash":
        # Write gửi content; Edit gửi old_string và new_string; MultiEdit gửi
        # danh sách edits. Lấy cả chữ cũ vì xoá code cũng là đụng vùng đó.
        parts = [tool_input, *(tool_input.get("edits") or [])]
        text = "\n".join(str(p.get(k) or "") for p in parts for k in ("content", "old_string", "new_string"))
        return [(tool_input.get("file_path") or "", text)]

    # Claude Code chỉ gửi bashEditDiff khi có ghi lại thay đổi của lệnh Bash;
    # tool_response có thể là chuỗi hoặc thiếu trường này.
    response = event.get("tool_response")
    diff = (response.get("bashEditDiff") if isinstance(response, dict) else None) or {}
    changed_lines = {}
    for f in diff.get("files") or []:
        lines = [l for h in f.get("hunks") or [] for l in h.get("lines") or []]
        changed_lines[f.get("filePath")] = "\n".join(l[1:] for l in lines if l[:1] in "+-")
    out = []
    for path in diff.get("changedFiles") or []:
        text = changed_lines.get(path)
        if not text:
            # Claude Code chỉ kèm diff cho vài tệp đầu; tệp còn lại thì đọc cả
            # tệp. Tệp đã xoá không đọc được: xét theo đường dẫn.
            try:
                with open(path, encoding="utf-8", errors="replace") as fh:
                    text = fh.read(MAX_READ)
            except OSError:
                text = ""
        out.append((path, text))
    return out


def state_dir(event):
    """Trả thư mục ghi các skill đã nhắc hoặc đã nạp, tạo nếu chưa có.

    Mỗi phiên một thư mục, và mỗi subagent một thư mục riêng: subagent có ngữ
    cảnh riêng nên skill nạp ở phiên chính không có trong đó.

    Tham số:
      - event: JSON của hook; dùng session_id và agent_id (chỉ có ở subagent).

    Trả None khi không dùng được thư mục tạm; khi đó hook vẫn nhắc, chỉ là có
    thể nhắc lặp.
    """
    root = Path(tempfile.gettempdir()) / f"edr-server-skill-trigger-{os.getuid()}"
    name = "-".join(filter(None, (event.get("session_id"), event.get("agent_id"))))
    # ID do Claude Code sinh, nhưng vẫn lọc để không ghép được "../" vào đường dẫn.
    path = root / re.sub(r"[^\w-]", "_", name or "unknown")
    try:
        root.mkdir(mode=0o700, exist_ok=True)
        # Thư mục tạm dùng chung cho mọi tài khoản trên máy: không theo symlink
        # và không dùng thư mục do người khác tạo sẵn.
        if root.is_symlink() or root.stat().st_uid != os.getuid():
            return None
        path.mkdir(exist_ok=True)
        return path
    except OSError:
        return None


def claim(state, skill):
    """Đánh dấu skill trong state; trả True nếu đây là lần đầu.

    O_EXCL khiến việc tạo tệp chỉ thành công một lần, nên khi Claude sửa nhiều
    tệp song song, chỉ một hook nhắc.
    """
    if state is None:
        return True
    try:
        os.close(os.open(state / skill, os.O_CREAT | os.O_EXCL | os.O_WRONLY, 0o600))
        return True
    except FileExistsError:
        return False
    except OSError:
        return True


def main():
    """Đọc một sự kiện ở stdin và in lời nhắc (JSON) ra stdout nếu có."""
    event = json.load(sys.stdin)
    name = event.get("hook_event_name")
    state = state_dir(event)

    if name == "SessionStart":
        if state is not None:
            shutil.rmtree(state, ignore_errors=True)
        return
    if event.get("tool_name") == "Skill":
        skill = str((event.get("tool_input") or {}).get("skill") or "")
        if skill in {rule[0] for rule in RULES}:
            claim(state, skill)
        return

    missing, files = [], []
    for path, text in edits(event):
        rel = repo_path(path) if path else None
        new = [s for s in (match(rel, text) if rel else []) if s not in missing and claim(state, s)]
        if new:
            missing += new
            files.append(rel)
    if not missing:
        return

    shown = ", ".join(files[:3]) + (f" và {len(files) - 3} tệp khác" if len(files) > 3 else "")
    # Viết như thông tin, không như mệnh lệnh: Claude Code có thể coi lời nhắc
    # dạng mệnh lệnh từ hook là prompt injection.
    message = (
        f"Thay đổi ở {shown} thuộc vùng của các skill chưa nạp trong phiên này: {', '.join(missing)}. "
        "Theo mục \"Skills by code area\" của AGENTS.md, các skill này được nạp bằng công cụ Skill "
        "(hoặc đọc .agents/skills/<tên>/SKILL.md) rồi thay đổi vừa rồi được đối chiếu lại với chúng, "
        "trước khi sửa tiếp. Skill nào đã có trong ngữ cảnh thì bỏ qua."
    )
    print(json.dumps({"hookSpecificOutput": {"hookEventName": name, "additionalContext": message}}, ensure_ascii=False))


if __name__ == "__main__":
    main()
