package model

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
)

var (
	ErrCommentConflict = errors.New("ticket changed on disk")
	ErrEmptyComment    = errors.New("comment is empty")
	ErrCommentPath     = errors.New("ticket path is outside the project")
)

// CommentAppend records the exact bytes on either side of an append so the
// reader can undo it without re-parsing the Ticket.
type CommentAppend struct {
	Path   string
	Before string
	After  string
}

// AppendTicketComment appends body under the Ticket's ## Comments heading. It
// refuses when the file no longer matches the content the reader loaded.
func AppendTicketComment(projectRoot, ticketPath, body, expectedContent string) (CommentAppend, error) {
	body = strings.ReplaceAll(body, "\r\n", "\n")
	body = strings.Trim(body, "\n")
	if strings.TrimSpace(body) == "" {
		return CommentAppend{}, ErrEmptyComment
	}

	info, err := validateCommentPath(projectRoot, ticketPath)
	if err != nil {
		return CommentAppend{}, err
	}

	data, err := os.ReadFile(ticketPath)
	if err != nil {
		return CommentAppend{}, err
	}
	if string(data) != expectedContent {
		return CommentAppend{}, ErrCommentConflict
	}

	content := string(data)
	nl := "\n"
	if strings.Contains(content, "\r\n") {
		nl = "\r\n"
	}
	body = strings.ReplaceAll(body, "\n", nl)
	if hasCommentsHeading(content) {
		if !strings.HasSuffix(content, nl) {
			content += nl
		}
		if !strings.HasSuffix(content, nl+nl) {
			content += nl
		}
		content += body + nl
	} else {
		if content != "" && !strings.HasSuffix(content, nl) {
			content += nl
		}
		if content != "" && !strings.HasSuffix(content, nl+nl) {
			content += nl
		}
		content += "## Comments" + nl + nl + body + nl
	}

	if err := writeCommentFile(ticketPath, []byte(content), info); err != nil {
		return CommentAppend{}, err
	}
	return CommentAppend{Path: ticketPath, Before: string(data), After: content}, nil
}

func hasCommentsHeading(content string) bool {
	for _, line := range strings.Split(content, "\n") {
		if reComments.MatchString(strings.TrimRight(line, "\r")) {
			return true
		}
	}
	return false
}

// UndoCommentAppend restores the bytes before the last append. It refuses when
// the Ticket changed after the append.
func UndoCommentAppend(projectRoot string, append CommentAppend) error {
	info, err := validateCommentPath(projectRoot, append.Path)
	if err != nil {
		return err
	}

	data, err := os.ReadFile(append.Path)
	if err != nil {
		return err
	}
	if string(data) != append.After {
		return ErrCommentConflict
	}
	return writeCommentFile(append.Path, []byte(append.Before), info)
}

func validateCommentPath(projectRoot, ticketPath string) (os.FileInfo, error) {
	if !isWithinRoot(projectRoot, ticketPath) {
		return nil, ErrCommentPath
	}
	info, err := os.Lstat(ticketPath)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, ErrCommentPath
	}
	realRoot, err := filepath.EvalSymlinks(projectRoot)
	if err != nil {
		return nil, err
	}
	realPath, err := filepath.EvalSymlinks(ticketPath)
	if err != nil {
		return nil, err
	}
	if !isWithinRoot(realRoot, realPath) {
		return nil, ErrCommentPath
	}
	return info, nil
}

func writeCommentFile(path string, data []byte, info os.FileInfo) error {
	if info.Mode().Perm()&0o222 == 0 {
		return os.ErrPermission
	}
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".matt-pm-comment-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if err := tmp.Chmod(info.Mode().Perm()); err != nil {
		tmp.Close()
		return err
	}
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmpName, path)
}
