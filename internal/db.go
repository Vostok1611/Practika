package internal

import (
	"database/sql"
	"encoding/json"
	"log"
	"strconv"

	_ "modernc.org/sqlite"
)

type StudentData struct {
	FullName   string `json:"full_name"`
	University string `json:"university"`
	Course     string `json:"course"`
	Direction  string `json:"direction"`
	Email      string `json:"email"`
	Phone      string `json:"phone"`
}

type Slot struct {
	ID              int
	StartDate       string
	EndDate         string
	MaxStudents     int
	CurrentStudents int
}

func InitDB() *sql.DB {
	db, err := sql.Open("sqlite", "./practice.db")
	if err != nil {
		log.Fatal("Ошибка открытия БД:", err)
	}

	createTableSQL := `
    CREATE TABLE IF NOT EXISTS students (
        id INTEGER PRIMARY KEY AUTOINCREMENT,
        telegram_id INTEGER,
        encrypted_data TEXT NOT NULL,
        status TEXT DEFAULT 'pending',
        created_at DATETIME DEFAULT CURRENT_TIMESTAMP
    );`

	_, err = db.Exec(createTableSQL)
	if err != nil {
		log.Fatal("Ошибка создания таблицы студентов:", err)
	}

	slotsTableSQL := `
    CREATE TABLE IF NOT EXISTS practice_slots (
        id INTEGER PRIMARY KEY AUTOINCREMENT,
        start_date DATE NOT NULL,
        end_date DATE NOT NULL,
        max_students INTEGER DEFAULT 5,
        current_students INTEGER DEFAULT 0
    );`

	_, err = db.Exec(slotsTableSQL)
	if err != nil {
		log.Fatal("Ошибка создания таблицы слотов:", err)
	}

	err = CreateGroupsTable(db)
	if err != nil {
		log.Fatal("Ошибка создания таблиц групп:", err)
	}

	err = CreateRemindersTable(db)
	if err != nil {
		log.Fatal("Ошибка создания таблицы напоминаний:", err)
	}

	err = CreateBasinTable(db)
	if err != nil {
		log.Fatal("Ошибка создания таблицы бассейна:", err)
	}

	err = CreateFeedbackTable(db)
	if err != nil {
		log.Fatal("Ошибка создания таблицы обратной связи:", err)
	}

	err = CreateTasksTable(db)
	if err != nil {
		log.Fatal("Ошибка создания таблиц заданий:", err)
	}

	log.Println("База данных готова")
	return db
}

func SaveStudent(db *sql.DB, telegramID int64, fullName, university, course, direction, email, phone string) error {
	data := StudentData{
		FullName:   fullName,
		University: university,
		Course:     course,
		Direction:  direction,
		Email:      email,
		Phone:      phone,
	}

	jsonData, err := json.Marshal(data)
	if err != nil {
		return err
	}

	encryptedData, err := Encrypt(string(jsonData))
	if err != nil {
		return err
	}

	query := `INSERT INTO students (telegram_id, encrypted_data, status) VALUES (?, ?, 'pending')`
	_, err = db.Exec(query, telegramID, encryptedData)
	return err
}

func GetStudent(db *sql.DB, telegramID int64) (fullName, university, course, direction, email, phone string, err error) {
	query := `SELECT encrypted_data FROM students WHERE telegram_id = ? ORDER BY id DESC LIMIT 1`
	var encryptedData string

	err = db.QueryRow(query, telegramID).Scan(&encryptedData)
	if err == sql.ErrNoRows {
		return "", "", "", "", "", "", nil
	}
	if err != nil {
		return "", "", "", "", "", "", err
	}

	decryptedData, err := Decrypt(encryptedData)
	if err != nil {
		return "", "", "", "", "", "", err
	}

	var data StudentData
	err = json.Unmarshal([]byte(decryptedData), &data)
	if err != nil {
		return "", "", "", "", "", "", err
	}

	return data.FullName, data.University, data.Course, data.Direction, data.Email, data.Phone, nil
}

func GetStudentByID(db *sql.DB, studentID int) (fullName string, telegramID int64, err error) {
	var encryptedData string
	query := `SELECT telegram_id, encrypted_data FROM students WHERE id = ?`
	err = db.QueryRow(query, studentID).Scan(&telegramID, &encryptedData)
	if err != nil {
		return "", 0, err
	}

	decryptedData, err := Decrypt(encryptedData)
	if err != nil {
		return "", 0, err
	}

	var data StudentData
	err = json.Unmarshal([]byte(decryptedData), &data)
	if err != nil {
		return "", 0, err
	}

	return data.FullName, telegramID, nil
}

func UpdateStudentStatus(db *sql.DB, telegramID int64, status string) error {
	query := `UPDATE students SET status = ? WHERE id = (SELECT id FROM students WHERE telegram_id = ? ORDER BY id DESC LIMIT 1)`
	_, err := db.Exec(query, status, telegramID)
	return err
}

func GetAllStudents(db *sql.DB) ([]struct {
	ID         int
	TelegramID int64
	Data       StudentData
	Status     string
	CreatedAt  string
}, error) {
	rows, err := db.Query("SELECT id, telegram_id, encrypted_data, status, created_at FROM students ORDER BY created_at DESC")
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var students []struct {
		ID         int
		TelegramID int64
		Data       StudentData
		Status     string
		CreatedAt  string
	}

	for rows.Next() {
		var id int
		var telegramID int64
		var encryptedData, status, createdAt string

		err := rows.Scan(&id, &telegramID, &encryptedData, &status, &createdAt)
		if err != nil {
			continue
		}

		decrypted, err := Decrypt(encryptedData)
		if err != nil {
			continue
		}

		var data StudentData
		json.Unmarshal([]byte(decrypted), &data)

		students = append(students, struct {
			ID         int
			TelegramID int64
			Data       StudentData
			Status     string
			CreatedAt  string
		}{id, telegramID, data, status, createdAt})
	}

	return students, nil
}

func CreateRemindersTable(db *sql.DB) error {
	query := `
    CREATE TABLE IF NOT EXISTS student_dates (
        id INTEGER PRIMARY KEY AUTOINCREMENT,
        student_id INTEGER,
        telegram_id INTEGER,
        full_name TEXT,
        start_date DATE,
        end_date DATE,
        reminder_3days_sent BOOLEAN DEFAULT 0,
        reminder_first_day_sent BOOLEAN DEFAULT 0
    );`
	_, err := db.Exec(query)
	return err
}

func AddSlot(db *sql.DB, startDate, endDate, maxStudents string) error {
	max, err := strconv.Atoi(maxStudents)
	if err != nil {
		return err
	}
	query := `INSERT INTO practice_slots (start_date, end_date, max_students) VALUES (?, ?, ?)`
	_, err = db.Exec(query, startDate, endDate, max)
	return err
}

func GetAvailableSlots(db *sql.DB) ([]Slot, error) {
	rows, err := db.Query(`
        SELECT id, start_date, end_date, max_students, current_students 
        FROM practice_slots 
        WHERE current_students < max_students 
        ORDER BY start_date ASC
    `)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var slots []Slot
	for rows.Next() {
		var s Slot
		rows.Scan(&s.ID, &s.StartDate, &s.EndDate, &s.MaxStudents, &s.CurrentStudents)
		slots = append(slots, s)
	}
	return slots, nil
}

func GetAllSlots(db *sql.DB) ([]Slot, error) {
	rows, err := db.Query(`
        SELECT id, start_date, end_date, max_students, current_students 
        FROM practice_slots 
        ORDER BY start_date ASC
    `)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var slots []Slot
	for rows.Next() {
		var s Slot
		rows.Scan(&s.ID, &s.StartDate, &s.EndDate, &s.MaxStudents, &s.CurrentStudents)
		slots = append(slots, s)
	}
	return slots, nil
}

func AssignNearestSlot(db *sql.DB) (*Slot, error) {
	slots, err := GetAvailableSlots(db)
	if err != nil {
		return nil, err
	}

	if len(slots) == 0 {
		return nil, nil
	}

	slot := &slots[0]

	_, err = db.Exec("UPDATE practice_slots SET current_students = current_students + 1 WHERE id = ?", slot.ID)
	if err != nil {
		return nil, err
	}

	return slot, nil
}
