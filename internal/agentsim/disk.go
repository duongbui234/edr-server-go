package agentsim

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
)

// Tệp này là đĩa giả của Máy (LLD 9.4 mục 7): tệp có đường dẫn Windows, nội dung, chủ sở hữu, quyền, và thư mục là
// liên kết. Bộ quét, khu cách ly và chặn ứng dụng của Agent giả lập làm việc trên nó, không đụng tệp thật nào.
//
// Agent thật giữ tệp bằng handle; ở đây handle là mã của dòng (diskNode.id). Dòng bị thay thì mã cũ không còn, nên
// thao tác theo mã không bao giờ rơi vào tệp khác vừa chen vào cùng tên.

// Loại của một thứ trên đĩa, cũng là giá trị cột disk_node.kind.
const (
	diskFolder = "folder"
	diskFile   = "file"
	diskLink   = "link"
)

// maxLinkHops: số liên kết tối đa đi qua khi mở một đường dẫn, để hai liên kết trỏ vào nhau không làm treo.
const maxLinkHops = 32

// detectionMarker mở đầu nội dung một tệp mà bộ quét giả coi là xấu; phần còn lại của dòng là loại phát hiện. Dấu
// nằm trong nội dung nên hai Máy có cùng tệp thì cùng phát hiện và cùng mã băm.
const detectionMarker = "LAB-MALWARE:"

// errFileNotFound: đường dẫn không dẫn tới tệp hay thư mục nào.
var errFileNotFound = errors.New("không có tệp ở đường dẫn này")

// DiskFile là một tệp đặt lên đĩa giả bằng State.PutFile.
type DiskFile struct {
	Path      string // Đường dẫn tuyệt đối, ví dụ `C:\KeToan\bin\hoadon.dll`.
	Content   []byte // Nội dung.
	Detection string // Khác rỗng thì tệp là mã độc giả thuộc loại này: dấu detectionMarker được thêm vào đầu nội dung.
	Owner     string // Chủ sở hữu, ví dụ `KT05\ketoan01`.
	ACL       string // Quyền dạng SDDL.
	Locked    bool   // Chương trình khác đang giữ: không đọc được để tính mã băm.
}

// DiskEntry là một dòng của State.Disk.
type DiskEntry struct {
	Path      string `json:"path"`                // Đường dẫn thật.
	Kind      string `json:"kind"`                // folder, file hoặc link.
	Target    string `json:"target,omitempty"`    // Đích, chỉ có ở link.
	Size      int64  `json:"size"`                // Cỡ tệp, byte.
	SHA256    string `json:"sha256,omitempty"`    // Mã băm của tệp, hex; có cả khi tệp bị khoá vì đây là góc nhìn của lab, không phải của Agent.
	Detection string `json:"detection,omitempty"` // Loại phát hiện nếu bộ quét coi tệp là xấu.
	Owner     string `json:"owner,omitempty"`     // Chủ sở hữu.
	ACL       string `json:"acl,omitempty"`       // Quyền.
	Locked    bool   `json:"locked,omitempty"`    // Đang bị chương trình khác giữ.
}

// diskNode là một dòng của bảng disk_node.
type diskNode struct {
	id      int64  // 0 với gốc ổ đĩa, vốn không có dòng.
	path    string // Đường dẫn thật, không đi qua liên kết nào.
	kind    string // diskFolder, diskFile hoặc diskLink.
	target  string // Đích của liên kết.
	content []byte // Nội dung tệp.
	owner   string // Chủ sở hữu.
	acl     string // Quyền.
	locked  bool   // Không đọc được để tính mã băm.
}

// entry đổi dòng sang dạng State.Disk trả.
func (n diskNode) entry() DiskEntry {
	e := DiskEntry{Path: n.path, Kind: n.kind, Target: n.target, Owner: n.owner, ACL: n.acl, Locked: n.locked}
	if n.kind == diskFile {
		e.Size, e.SHA256, e.Detection = int64(len(n.content)), hashOf(n.content), detectionOf(n.content)
	}
	return e
}

// hash tính mã băm của tệp như Agent đọc nó, dạng hex; rỗng khi tệp bị chương trình khác khoá.
func (n diskNode) hash() string {
	if n.locked {
		return ""
	}
	return hashOf(n.content)
}

// hashOf trả SHA-256 của content, 64 ký tự hex thường như hợp đồng dùng.
func hashOf(content []byte) string {
	sum := sha256.Sum256(content)
	return hex.EncodeToString(sum[:])
}

// detectionOf là bộ quét giả: trả loại phát hiện của nội dung, rỗng khi sạch.
func detectionOf(content []byte) string {
	line, found := bytes.CutPrefix(content, []byte(detectionMarker))
	if !found {
		return ""
	}
	line, _, _ = bytes.Cut(line, []byte("\n"))
	return string(line)
}

// sqlReader là phần chung của *sql.DB và *sql.Tx mà các hàm đọc cần. Đang trong giao dịch thì phải đọc qua chính
// giao dịch đó: tệp trạng thái chỉ có một kết nối, đọc qua DB sẽ chờ mãi.
type sqlReader interface {
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

// nodeColumns là các cột scanNode đọc, theo thứ tự.
const nodeColumns = `id, path, kind, target, content, owner, acl, locked`

// scanNode đọc một dòng có các cột nodeColumns. Trả errFileNotFound khi không có dòng, lỗi khác của driver trả nguyên.
func scanNode(row interface{ Scan(...any) error }) (diskNode, error) {
	var n diskNode
	err := row.Scan(&n.id, &n.path, &n.kind, &n.target, &n.content, &n.owner, &n.acl, &n.locked)
	if errors.Is(err, sql.ErrNoRows) {
		return diskNode{}, errFileNotFound
	}
	if err != nil {
		return diskNode{}, fmt.Errorf("đọc đĩa giả: %w", err)
	}
	return n, nil
}

// nodeAt đọc đúng thứ nằm ở path, không đi theo liên kết. Trả errFileNotFound khi không có gì.
func nodeAt(ctx context.Context, q sqlReader, path string) (diskNode, error) {
	return scanNode(q.QueryRowContext(ctx, `SELECT `+nodeColumns+` FROM disk_node WHERE path_key = ?`, diskKey(path)))
}

// nodeByID đọc lại một thứ theo mã, như đọc qua handle đang mở. Trả errFileNotFound khi nó đã bị xoá hay thay.
func nodeByID(ctx context.Context, q sqlReader, id int64) (diskNode, error) {
	return scanNode(q.QueryRowContext(ctx, `SELECT `+nodeColumns+` FROM disk_node WHERE id = ?`, id))
}

// resolvePath mở path như Windows mở một tệp: đi hết mọi liên kết, không phân biệt hoa thường.
//
// Trả thứ ở cuối đường; path của nó là tên thật mà GetFinalPathNameByHandle cho. Lỗi: errFileNotFound khi thiếu một
// tầng, một tầng ở giữa là tệp, hoặc đi qua quá maxLinkHops liên kết; lỗi khác khi đọc tệp trạng thái lỗi.
func resolvePath(ctx context.Context, q sqlReader, path string) (diskNode, error) {
	parts := strings.Split(path, `\`)
	at := diskNode{path: parts[0], kind: diskFolder} // Gốc ổ đĩa luôn có.
	hops := 0
	for i := 1; i < len(parts); i++ {
		if at.kind != diskFolder {
			return diskNode{}, errFileNotFound
		}
		next, err := nodeAt(ctx, q, at.path+`\`+parts[i])
		if err != nil {
			return diskNode{}, err
		}
		if next.kind != diskLink {
			at = next
			continue
		}
		if hops++; hops > maxLinkHops {
			return diskNode{}, fmt.Errorf("đi qua hơn %d liên kết: %w", maxLinkHops, errFileNotFound)
		}
		// Bắt đầu lại từ đích của liên kết, với phần đường dẫn còn lại.
		parts = append(strings.Split(next.target, `\`), parts[i+1:]...)
		at, i = diskNode{path: parts[0], kind: diskFolder}, 0
	}
	return at, nil
}

// inTx chạy do trong một giao dịch.
//
// Tham số:
//   - ctx:  huỷ thì bỏ giao dịch.
//   - what: tên việc, để bọc lỗi mở và commit.
//   - do:   phần đọc, ghi; chỉ được dùng tx, không dùng s.db.
//
// Trả nguyên lỗi của do, hoặc lỗi của tệp; khi đó không có gì được ghi.
func (s *State) inTx(ctx context.Context, what string, do func(tx *sql.Tx) error) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("mở giao dịch %s: %w", what, err)
	}
	defer func() { _ = tx.Rollback() }() // Sau Commit thì không làm gì.
	if err := do(tx); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit %s: %w", what, err)
	}
	return nil
}

// insertNode thêm một thứ vào đĩa giả. Trả mã của nó; lỗi khi path đã có hoặc ghi tệp lỗi.
func insertNode(ctx context.Context, tx *sql.Tx, n diskNode) (int64, error) {
	var id int64
	err := tx.QueryRowContext(ctx, `
		INSERT INTO disk_node (path, path_key, kind, target, content, owner, acl, locked) VALUES (?, ?, ?, ?, ?, ?, ?, ?) RETURNING id`,
		n.path, diskKey(n.path), n.kind, n.target, notNil(n.content), n.owner, n.acl, n.locked).Scan(&id)
	if err != nil {
		return 0, fmt.Errorf("ghi đĩa giả: %w", err)
	}
	return id, nil
}

// makeFolders mở thư mục path như người dùng, tạo tầng còn thiếu và đi theo liên kết. Chỉ dùng để dựng đĩa giả; Agent
// khôi phục tệp phải dùng openFolders, vốn không đi theo liên kết.
//
// Trả tên thật của thư mục; lỗi khi một tầng là tệp, hoặc liên kết trỏ tới chỗ không có.
func makeFolders(ctx context.Context, tx *sql.Tx, path string) (string, error) {
	if !strings.Contains(path, `\`) {
		return path, nil // Gốc ổ đĩa.
	}
	parent, err := makeFolders(ctx, tx, parentPath(path))
	if err != nil {
		return "", err
	}
	path = parent + `\` + baseName(path)
	node, err := resolvePath(ctx, tx, path)
	if errors.Is(err, errFileNotFound) {
		_, err = insertNode(ctx, tx, diskNode{path: path, kind: diskFolder})
		return path, err
	}
	if err == nil && node.kind != diskFolder {
		return "", fmt.Errorf("%s là tệp, không phải thư mục", node.path)
	}
	return node.path, err
}

// PutFile ghi một tệp lên đĩa giả, tạo thư mục còn thiếu. Đã có tệp ở đó thì ghi đè nội dung và giữ mã tệp, như một
// chương trình mở tệp ra ghi lại.
//
// Trả tệp vừa ghi. Lỗi khi đường dẫn không tuyệt đối, một tầng của nó là tệp, hoặc chỗ đó là thư mục.
func (s *State) PutFile(ctx context.Context, f DiskFile) (DiskEntry, error) {
	path, err := cleanDiskPath(f.Path)
	if err != nil {
		return DiskEntry{}, err
	}
	node := diskNode{kind: diskFile, content: f.Content, owner: f.Owner, acl: f.ACL, locked: f.Locked}
	if f.Detection != "" {
		node.content = append([]byte(detectionMarker+f.Detection+"\n"), f.Content...)
	}
	err = s.inTx(ctx, "đặt tệp", func(tx *sql.Tx) error {
		folder, err := makeFolders(ctx, tx, parentPath(path))
		if err != nil {
			return err
		}
		node.path = folder + `\` + baseName(path)
		old, err := resolvePath(ctx, tx, node.path)
		switch {
		case errors.Is(err, errFileNotFound):
			_, err = insertNode(ctx, tx, node)
			return err
		case err != nil:
			return err
		case old.kind != diskFile:
			return fmt.Errorf("%s là thư mục", old.path)
		}
		node.path = old.path
		if _, err := tx.ExecContext(ctx, `UPDATE disk_node SET content = ?, owner = ?, acl = ?, locked = ? WHERE id = ?`,
			notNil(node.content), node.owner, node.acl, node.locked, old.id); err != nil {
			return fmt.Errorf("ghi đĩa giả: %w", err)
		}
		return nil
	})
	return node.entry(), err
}

// LinkFolder thay path bằng một liên kết tới target, như người dùng xoá thư mục rồi tạo junction cùng tên. Mọi thứ
// đang nằm trong path mất theo. target không cần có sẵn.
//
// Trả lỗi khi một trong hai đường dẫn không tuyệt đối hoặc ghi tệp lỗi.
func (s *State) LinkFolder(ctx context.Context, path, target string) error {
	path, err := cleanDiskPath(path)
	if err != nil {
		return err
	}
	if target, err = cleanDiskPath(target); err != nil {
		return err
	}
	return s.inTx(ctx, "tạo liên kết", func(tx *sql.Tx) error {
		parent, err := makeFolders(ctx, tx, parentPath(path))
		if err != nil {
			return err
		}
		path = parent + `\` + baseName(path)
		if _, err := removeTree(ctx, tx, path); err != nil {
			return err
		}
		_, err = insertNode(ctx, tx, diskNode{path: path, kind: diskLink, target: target})
		return err
	})
}

// RemovePath xoá thứ nằm ở path, cùng mọi thứ bên trong khi đó là thư mục. Liên kết ở path bị xoá, đích của nó thì
// không. Trả errFileNotFound khi không có gì để xoá.
func (s *State) RemovePath(ctx context.Context, path string) error {
	path, err := cleanDiskPath(path)
	if err != nil {
		return err
	}
	return s.inTx(ctx, "xoá đường dẫn", func(tx *sql.Tx) error {
		parent, err := resolvePath(ctx, tx, parentPath(path))
		if err != nil {
			return err
		}
		removed, err := removeTree(ctx, tx, parent.path+`\`+baseName(path))
		if err == nil && removed == 0 {
			return errFileNotFound
		}
		return err
	})
}

// removeTree xoá path và mọi thứ bên dưới. Trả số dòng đã xoá; lỗi khi ghi tệp lỗi.
func removeTree(ctx context.Context, tx *sql.Tx, path string) (int64, error) {
	key := diskKey(path)
	// Mọi khoá bắt đầu bằng `key\` nằm giữa `key\` và `key]`, vì "]" đứng ngay sau "\" trong ASCII. Không dùng LIKE:
	// tên tệp được có "%" và "_".
	res, err := tx.ExecContext(ctx, `DELETE FROM disk_node WHERE path_key = ? OR (path_key > ? AND path_key < ?)`, key, key+`\`, key+`]`)
	if err != nil {
		return 0, fmt.Errorf("xoá trên đĩa giả: %w", err)
	}
	return res.RowsAffected()
}

// Disk liệt kê mọi thứ trên đĩa giả, theo đường dẫn. Trả lỗi khi đọc tệp lỗi.
func (s *State) Disk(ctx context.Context) ([]DiskEntry, error) {
	nodes, err := diskNodes(ctx, s.db, `ORDER BY path_key`)
	if err != nil {
		return nil, err
	}
	out := make([]DiskEntry, 0, len(nodes)) // Không nil, để đĩa trống in ra [] thay vì null.
	for _, n := range nodes {
		out = append(out, n.entry())
	}
	return out, nil
}

// diskNodes đọc các dòng của disk_node; tail là phần WHERE, ORDER BY viết sẵn trong mã, không ghép dữ liệu ngoài.
// Trả lỗi khi đọc tệp lỗi.
func diskNodes(ctx context.Context, q sqlReader, tail string) ([]diskNode, error) {
	rows, err := q.QueryContext(ctx, `SELECT `+nodeColumns+` FROM disk_node `+tail)
	if err != nil {
		return nil, fmt.Errorf("đọc đĩa giả: %w", err)
	}
	var (
		out []diskNode
		n   diskNode
	)
	for err == nil && rows.Next() {
		if n, err = scanNode(rows); err == nil {
			out = append(out, n)
		}
	}
	if err := errors.Join(err, rows.Err(), rows.Close()); err != nil {
		return nil, fmt.Errorf("đọc đĩa giả: %w", err)
	}
	return out, nil
}
