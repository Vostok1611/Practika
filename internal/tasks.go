package internal

import (
	"database/sql"
	"log"
	"time"
)

type Task struct {
	ID          int
	GroupID     int
	Title       string
	Description string
	Deadline    string
	CreatedAt   string
}

type TaskSubmission struct {
	ID          int
	TaskID      int
	StudentID   int64
	Status      string
	Link        string
	SubmittedAt string
	CheckedAt   string
}

func CreateTasksTable(db *sql.DB) error {
	queries := []string{
		`CREATE TABLE IF NOT EXISTS tasks (
            id INTEGER PRIMARY KEY AUTOINCREMENT,
            group_id INTEGER,
            title TEXT NOT NULL,
            description TEXT,
            deadline DATE,
            created_at DATETIME DEFAULT CURRENT_TIMESTAMP
        );`,
		`CREATE TABLE IF NOT EXISTS task_submissions (
            id INTEGER PRIMARY KEY AUTOINCREMENT,
            task_id INTEGER,
            student_id INTEGER,
            status TEXT DEFAULT 'pending',
            link TEXT,
            submitted_at DATETIME,
            checked_at DATETIME,
            FOREIGN KEY (task_id) REFERENCES tasks(id),
            FOREIGN KEY (student_id) REFERENCES students(telegram_id)
        );`,
	}

	for _, query := range queries {
		_, err := db.Exec(query)
		if err != nil {
			return err
		}
	}

	log.Println("Таблицы заданий созданы")
	return nil
}

func GetTasksForGroup(db *sql.DB, groupID int) ([]Task, error) {
	rows, err := db.Query(`
        SELECT id, title, description, deadline, created_at 
        FROM tasks 
        WHERE group_id = ? OR group_id = 0
        ORDER BY deadline ASC
    `, groupID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var tasks []Task
	for rows.Next() {
		var t Task
		var deadline sql.NullString
		err := rows.Scan(&t.ID, &t.Title, &t.Description, &deadline, &t.CreatedAt)
		if err != nil {
			continue
		}
		if deadline.Valid {
			t.Deadline = deadline.String
		}
		tasks = append(tasks, t)
	}
	return tasks, nil
}

func AddTask(db *sql.DB, groupID int, title, description, deadline string) error {
	query := `INSERT INTO tasks (group_id, title, description, deadline) VALUES (?, ?, ?, ?)`
	_, err := db.Exec(query, groupID, title, description, deadline)
	return err
}

func GetTaskSubmissions(db *sql.DB, studentID int64) ([]TaskSubmission, error) {
	rows, err := db.Query(`
        SELECT id, task_id, status, link, submitted_at 
        FROM task_submissions 
        WHERE student_id = ?
        ORDER BY submitted_at DESC
    `, studentID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var submissions []TaskSubmission
	for rows.Next() {
		var s TaskSubmission
		var submittedAt sql.NullString
		err := rows.Scan(&s.ID, &s.TaskID, &s.Status, &s.Link, &submittedAt)
		if err != nil {
			continue
		}
		if submittedAt.Valid {
			s.SubmittedAt = submittedAt.String
		}
		submissions = append(submissions, s)
	}
	return submissions, nil
}

func SubmitTask(db *sql.DB, taskID int, studentID int64, link string) error {
	var count int
	db.QueryRow("SELECT COUNT(*) FROM task_submissions WHERE task_id = ? AND student_id = ?", taskID, studentID).Scan(&count)

	now := time.Now().Format("2006-01-02 15:04:05")
	status := "completed"

	var deadline sql.NullString
	db.QueryRow("SELECT deadline FROM tasks WHERE id = ?", taskID).Scan(&deadline)
	if deadline.Valid && deadline.String != "" {
		deadlineTime, err := time.Parse("2006-01-02", deadline.String)
		if err == nil && time.Now().After(deadlineTime) {
			status = "late"
		}
	}

	if count > 0 {
		_, err := db.Exec(`
            UPDATE task_submissions 
            SET status = ?, link = ?, submitted_at = ?
            WHERE task_id = ? AND student_id = ?
        `, status, link, now, taskID, studentID)
		return err
	}

	_, err := db.Exec(`
        INSERT INTO task_submissions (task_id, student_id, status, link, submitted_at)
        VALUES (?, ?, ?, ?, ?)
    `, taskID, studentID, status, link, now)
	return err
}

func GetAllSubmissions(db *sql.DB) ([]TaskSubmission, error) {
	rows, err := db.Query(`
        SELECT id, task_id, student_id, status, link, submitted_at, checked_at 
        FROM task_submissions 
        ORDER BY submitted_at DESC
    `)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var submissions []TaskSubmission
	for rows.Next() {
		var s TaskSubmission
		err := rows.Scan(&s.ID, &s.TaskID, &s.StudentID, &s.Status, &s.Link, &s.SubmittedAt, &s.CheckedAt)
		if err != nil {
			continue
		}
		submissions = append(submissions, s)
	}
	return submissions, nil
}
