package internal

import (
	"database/sql"
	"fmt"
	"log"
	"time"
)

type BasinParticipant struct {
	ID         int
	StudentID  int64
	TelegramID int64
	FullName   string
	StartDate  string
	EndDate    string
	JoinedAt   string
}

func CreateBasinTable(db *sql.DB) error {
	query := `
    CREATE TABLE IF NOT EXISTS basin_participants (
        id INTEGER PRIMARY KEY AUTOINCREMENT,
        student_id INTEGER,
        telegram_id INTEGER,
        full_name TEXT,
        practice_start_date DATE,
        practice_end_date DATE,
        joined_at DATETIME DEFAULT CURRENT_TIMESTAMP
    );`
	_, err := db.Exec(query)
	if err != nil {
		return err
	}

	_, err = db.Exec("ALTER TABLE students ADD COLUMN basin_flag INTEGER DEFAULT 0")
	if err != nil {
		log.Println("Примечание: колонка basin_flag уже существует")
	}

	log.Println("Таблица бассейна создана")
	return nil
}

func GetBasinDates() (startDate, endDate time.Time) {
	basinStart := time.Date(2026, time.June, 15, 0, 0, 0, 0, time.Local)
	basinEnd := time.Date(2026, time.June, 25, 0, 0, 0, 0, time.Local)
	return basinStart, basinEnd
}

func CheckBasinConflict(practiceStart, practiceEnd string) (bool, string) {
	practiceStartDate, err := time.Parse("2006-01-02", practiceStart)
	if err != nil {
		return false, ""
	}

	practiceEndDate, err := time.Parse("2006-01-02", practiceEnd)
	if err != nil {
		return false, ""
	}

	basinStart, basinEnd := GetBasinDates()

	if practiceStartDate.Before(basinEnd) && practiceEndDate.After(basinStart) {
		return true, fmt.Sprintf("%s - %s", basinStart.Format("02.01.2006"), basinEnd.Format("02.01.2006"))
	}

	return false, ""
}

func AddToBasin(db *sql.DB, studentID int, telegramID int64, fullName, practiceStart, practiceEnd string) error {
	query := `INSERT INTO basin_participants (student_id, telegram_id, full_name, practice_start_date, practice_end_date)
              VALUES (?, ?, ?, ?, ?)`
	_, err := db.Exec(query, studentID, telegramID, fullName, practiceStart, practiceEnd)
	if err != nil {
		return err
	}

	_, err = db.Exec("UPDATE students SET basin_flag = 1 WHERE id = ?", studentID)
	if err != nil {
		return err
	}

	log.Printf("Студент %s добавлен в бассейн", fullName)
	return nil
}

func IsInBasin(db *sql.DB, studentID int) (bool, error) {
	var count int
	err := db.QueryRow("SELECT COUNT(*) FROM basin_participants WHERE student_id = ?", studentID).Scan(&count)
	if err != nil {
		return false, err
	}
	return count > 0, nil
}

func GetBasinMaterials() string {
	return "Подготовительные материалы для бассейна:\n" +
		"1. Видео-лекция: https://youtu.be/example\n" +
		"2. Статья: https://21-school.ru/basin-guide\n" +
		"3. Тренажёр: https://practice.21-school.ru/trainer\n" +
		"4. Расписание интенсивов: https://21-school.ru/schedule\n"
}

func GetBasinSchedule() string {
	basinStart, basinEnd := GetBasinDates()
	return fmt.Sprintf("Расписание отборочного интенсива 'Бассейн':\n"+
		"Даты проведения: %s - %s\n\n"+
		"Понедельник-пятница: 10:00 - 18:00\n"+
		"Суббота: 10:00 - 15:00\n"+
		"Воскресенье: выходной\n\n"+
		"Место: г. Уфа, ул. Заки Валиди, 32/2б",
		basinStart.Format("02.01.2006"), basinEnd.Format("02.01.2006"))
}

func GetBasinParticipants(db *sql.DB) ([]BasinParticipant, error) {
	rows, err := db.Query(`
        SELECT id, student_id, telegram_id, full_name, practice_start_date, practice_end_date, joined_at
        FROM basin_participants
        ORDER BY joined_at DESC
    `)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var participants []BasinParticipant
	for rows.Next() {
		var p BasinParticipant
		err := rows.Scan(&p.ID, &p.StudentID, &p.TelegramID, &p.FullName, &p.StartDate, &p.EndDate, &p.JoinedAt)
		if err != nil {
			continue
		}
		participants = append(participants, p)
	}
	return participants, nil
}
