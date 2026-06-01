package internal

import (
	"database/sql"
	"log"
)

type Feedback struct {
	ID        int
	GroupID   int
	GroupName string
	Rating    int
	Comment   string
	CreatedAt string
}

func CreateFeedbackTable(db *sql.DB) error {
	query := `
    CREATE TABLE IF NOT EXISTS feedback_anon (
        id INTEGER PRIMARY KEY AUTOINCREMENT,
        group_id INTEGER,
        group_name TEXT,
        rating INTEGER,
        comment TEXT,
        created_at DATETIME DEFAULT CURRENT_TIMESTAMP
    );`
	_, err := db.Exec(query)
	if err != nil {
		return err
	}

	log.Println("Таблица обратной связи создана")
	return nil
}

func SaveFeedback(db *sql.DB, groupID int, groupName string, rating int, comment string) error {
	query := `INSERT INTO feedback_anon (group_id, group_name, rating, comment) VALUES (?, ?, ?, ?)`
	_, err := db.Exec(query, groupID, groupName, rating, comment)
	return err
}

func GetAllFeedback(db *sql.DB) ([]Feedback, error) {
	rows, err := db.Query(`
		SELECT id, group_id, group_name, rating, comment, created_at 
		FROM feedback_anon 
		ORDER BY created_at DESC
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var feedbacks []Feedback
	for rows.Next() {
		var f Feedback
		err := rows.Scan(&f.ID, &f.GroupID, &f.GroupName, &f.Rating, &f.Comment, &f.CreatedAt)
		if err != nil {
			continue
		}
		feedbacks = append(feedbacks, f)
	}
	return feedbacks, nil
}

func GetFeedbackStats(db *sql.DB) (map[string]interface{}, error) {
	stats := make(map[string]interface{})

	var total int
	db.QueryRow("SELECT COUNT(*) FROM feedback_anon").Scan(&total)
	stats["total"] = total

	var avgRating float64
	db.QueryRow("SELECT AVG(rating) FROM feedback_anon").Scan(&avgRating)
	stats["avg_rating"] = avgRating

	var ratingCounts = make(map[int]int)
	for i := 1; i <= 5; i++ {
		var count int
		db.QueryRow("SELECT COUNT(*) FROM feedback_anon WHERE rating = ?", i).Scan(&count)
		ratingCounts[i] = count
	}
	stats["rating_counts"] = ratingCounts

	return stats, nil
}
