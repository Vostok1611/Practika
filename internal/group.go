package internal

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"log"
)

type Group struct {
	ID       int
	Name     string
	CaseLink string
}

type GroupMember struct {
	GroupID   int
	StudentID int64
}

type GroupMemberInfo struct {
	TelegramID int64
	FullName   string
}

func CreateGroupsTable(db *sql.DB) error {
	queries := []string{
		`CREATE TABLE IF NOT EXISTS groups (
            id INTEGER PRIMARY KEY AUTOINCREMENT,
            name TEXT UNIQUE NOT NULL,
            case_link TEXT,
            created_at DATETIME DEFAULT CURRENT_TIMESTAMP
        );`,
		`CREATE TABLE IF NOT EXISTS group_members (
            group_id INTEGER,
            student_id INTEGER,
            joined_at DATETIME DEFAULT CURRENT_TIMESTAMP,
            FOREIGN KEY (group_id) REFERENCES groups(id),
            FOREIGN KEY (student_id) REFERENCES students(telegram_id),
            PRIMARY KEY (group_id, student_id)
        );`,
	}

	for _, query := range queries {
		_, err := db.Exec(query)
		if err != nil {
			return err
		}
	}

	log.Println("Таблицы групп созданы")
	return nil
}

func ClearGroups(db *sql.DB) error {
	_, err := db.Exec("DELETE FROM group_members")
	if err != nil {
		return err
	}
	_, err = db.Exec("DELETE FROM groups")
	if err != nil {
		return err
	}
	log.Println("Существующие группы очищены")
	return nil
}

func FormGroups(db *sql.DB) error {
	err := ClearGroups(db)
	if err != nil {
		return err
	}

	rows, err := db.Query("SELECT telegram_id, encrypted_data FROM students WHERE status = 'pending' OR status = 'grouped'")
	if err != nil {
		return err
	}
	defer rows.Close()

	type StudentInfo struct {
		TelegramID int64
		Direction  string
		FullName   string
	}

	var students []StudentInfo
	var directions []string

	for rows.Next() {
		var telegramID int64
		var encryptedData string

		err := rows.Scan(&telegramID, &encryptedData)
		if err != nil {
			continue
		}

		decrypted, err := Decrypt(encryptedData)
		if err != nil {
			continue
		}

		var data StudentData
		err = json.Unmarshal([]byte(decrypted), &data)
		if err != nil {
			continue
		}

		students = append(students, StudentInfo{
			TelegramID: telegramID,
			Direction:  data.Direction,
			FullName:   data.FullName,
		})

		found := false
		for _, d := range directions {
			if d == data.Direction {
				found = true
				break
			}
		}
		if !found && data.Direction != "" {
			directions = append(directions, data.Direction)
		}
	}

	if len(students) == 0 {
		log.Println("Нет студентов для распределения")
		return nil
	}

	groupCounter := make(map[string]int)

	for _, direction := range directions {
		var dirStudents []StudentInfo
		for _, s := range students {
			if s.Direction == direction {
				dirStudents = append(dirStudents, s)
			}
		}

		if len(dirStudents) == 0 {
			continue
		}

		groupSize := 4
		groupNum := 1

		for i := 0; i < len(dirStudents); i += groupSize {
			end := i + groupSize
			if end > len(dirStudents) {
				end = len(dirStudents)
			}

			group := dirStudents[i:end]
			if len(group) < 2 {
				if groupNum > 1 {
					continue
				}
			}

			groupName := fmt.Sprintf("%s_%d", direction, groupNum)
			for {
				var exists int
				db.QueryRow("SELECT COUNT(*) FROM groups WHERE name = ?", groupName).Scan(&exists)
				if exists == 0 {
					break
				}
				groupNum++
				groupName = fmt.Sprintf("%s_%d", direction, groupNum)
			}

			caseLink := fmt.Sprintf("https://github.com/practice/case_%s", groupName)

			result, err := db.Exec("INSERT INTO groups (name, case_link) VALUES (?, ?)", groupName, caseLink)
			if err != nil {
				log.Println("Ошибка создания группы:", err)
				continue
			}

			groupID, _ := result.LastInsertId()

			for _, student := range group {
				_, err := db.Exec("INSERT INTO group_members (group_id, student_id) VALUES (?, ?)", groupID, student.TelegramID)
				if err != nil {
					log.Println("Ошибка добавления участника:", err)
					continue
				}
				UpdateStudentStatus(db, student.TelegramID, "grouped")
			}

			log.Printf("Создана группа %s: %d участников", groupName, len(group))
			groupNum++
			groupCounter[direction]++
		}
	}

	log.Printf("Всего создано групп: %d", len(groupCounter))
	return nil
}

func GetStudentGroup(db *sql.DB, telegramID int64) (*Group, []int64, error) {
	query := `SELECT g.id, g.name, g.case_link FROM groups g
              JOIN group_members gm ON g.id = gm.group_id
              WHERE gm.student_id = ?`

	var group Group
	err := db.QueryRow(query, telegramID).Scan(&group.ID, &group.Name, &group.CaseLink)
	if err != nil {
		return nil, nil, err
	}

	rows, err := db.Query("SELECT student_id FROM group_members WHERE group_id = ?", group.ID)
	if err != nil {
		return &group, nil, err
	}
	defer rows.Close()

	var members []int64
	for rows.Next() {
		var id int64
		rows.Scan(&id)
		members = append(members, id)
	}

	return &group, members, nil
}

func GetGroupMembersWithNames(db *sql.DB, groupID int) ([]GroupMemberInfo, error) {
	rows, err := db.Query(`
        SELECT gm.student_id, s.encrypted_data 
        FROM group_members gm
        JOIN students s ON gm.student_id = s.telegram_id
        WHERE gm.group_id = ?
    `, groupID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var members []GroupMemberInfo
	for rows.Next() {
		var studentID int64
		var encryptedData string
		err := rows.Scan(&studentID, &encryptedData)
		if err != nil {
			continue
		}

		decrypted, err := Decrypt(encryptedData)
		if err != nil {
			continue
		}

		var data StudentData
		json.Unmarshal([]byte(decrypted), &data)

		members = append(members, GroupMemberInfo{
			TelegramID: studentID,
			FullName:   data.FullName,
		})
	}
	return members, nil
}

func GetAllGroups(db *sql.DB) ([]Group, error) {
	rows, err := db.Query("SELECT id, name, case_link, created_at FROM groups ORDER BY created_at DESC")
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var groups []Group
	for rows.Next() {
		var g Group
		var createdAt string
		rows.Scan(&g.ID, &g.Name, &g.CaseLink, &createdAt)
		groups = append(groups, g)
	}

	return groups, nil
}
