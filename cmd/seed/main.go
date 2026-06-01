package main

import (
	"database/sql"
	"fmt"
	"log"

	"github.com/yourusername/practice-bot/internal"
	_ "modernc.org/sqlite"
)

func main() {
	db, err := sql.Open("sqlite", "./practice.db")
	if err != nil {
		log.Fatal(err)
	}
	defer db.Close()

	// Очищаем все таблицы
	db.Exec("DELETE FROM students")
	db.Exec("DELETE FROM groups")
	db.Exec("DELETE FROM group_members")
	db.Exec("DELETE FROM student_dates")
	db.Exec("DELETE FROM basin_participants")
	db.Exec("DELETE FROM feedback_anon")
	db.Exec("UPDATE practice_slots SET current_students = 0")
	db.Exec("DELETE FROM practice_slots")

	log.Println("База данных очищена")

	// 1. Добавляем слоты
	slots := []struct {
		startDate   string
		endDate     string
		maxStudents int
	}{
		{"2026-06-01", "2026-06-10", 3},
		{"2026-06-15", "2026-06-25", 4},
		{"2026-07-01", "2026-07-10", 3},
		{"2026-07-15", "2026-07-25", 5},
	}

	for _, s := range slots {
		err := internal.AddSlot(db, s.startDate, s.endDate, fmt.Sprintf("%d", s.maxStudents))
		if err != nil {
			log.Printf("Ошибка добавления слота %s: %v", s.startDate, err)
		} else {
			log.Printf("Добавлен слот: %s - %s (макс: %d)", s.startDate, s.endDate, s.maxStudents)
		}
	}

	// 2. Добавляем студентов
	testData := []struct {
		id         int64
		fullName   string
		university string
		course     string
		direction  string
	}{
		{111111111, "Иванов Иван Иванович", "МГУ", "3 курс", "Программирование"},
		{222222222, "Петров Петр Петрович", "МГУ", "3 курс", "Программирование"},
		{333333333, "Сидоров Сидор Сидорович", "МГУ", "3 курс", "Программирование"},
		{444444444, "Козлова Анна Сергеевна", "МГУ", "3 курс", "Программирование"},
		{555555555, "Смирнова Ольга Владимировна", "МГУ", "3 курс", "Биоинформатика"},
		{666666666, "Васильев Андрей Петрович", "МГУ", "3 курс", "Биоинформатика"},
		{777777777, "Морозова Екатерина Дмитриевна", "МГУ", "3 курс", "Дизайн"},
		{888888888, "Новиков Дмитрий Алексеевич", "МГУ", "3 курс", "Дизайн"},
		{999999999, "Федорова Мария Сергеевна", "МГУ", "3 курс", "Менеджмент"},
	}

	var studentIDs []int
	for _, s := range testData {
		err := internal.SaveStudent(db, s.id, s.fullName, s.university, s.course, s.direction)
		if err != nil {
			log.Printf("Ошибка добавления %s: %v", s.fullName, err)
		} else {
			log.Printf("Добавлен студент: %s (%s)", s.fullName, s.direction)

			// Получаем ID студента
			var studentID int
			db.QueryRow("SELECT id FROM students WHERE telegram_id = ? ORDER BY id DESC LIMIT 1", s.id).Scan(&studentID)
			studentIDs = append(studentIDs, studentID)
		}
	}

	// 3. Назначаем даты практики (автоматически через слоты)
	for i, studentID := range studentIDs {
		slot, err := internal.AssignNearestSlot(db)
		if err != nil || slot == nil {
			log.Printf("Нет свободных слотов для студента %d", studentID)
			continue
		}

		// Получаем telegram_id и ФИО
		var telegramID int64
		var fullName string
		db.QueryRow("SELECT telegram_id, encrypted_data FROM students WHERE id = ?", studentID).Scan(&telegramID, &fullName)

		err = internal.SetStudentPracticeDates(db, studentID, telegramID, testData[i].fullName, slot.StartDate, slot.EndDate)
		if err != nil {
			log.Printf("Ошибка назначения дат: %v", err)
		} else {
			log.Printf("Назначены даты для %s: %s", testData[i].fullName, slot.StartDate)
		}
	}

	// 4. Добавляем некоторых студентов в бассейн
	basinStudents := []int{studentIDs[0], studentIDs[1], studentIDs[4]}
	for _, studentID := range basinStudents {
		var telegramID int64
		var fullName, startDate, endDate string
		db.QueryRow(`
			SELECT s.telegram_id, sd.full_name, sd.start_date, sd.end_date 
			FROM students s 
			JOIN student_dates sd ON s.id = sd.student_id 
			WHERE s.id = ?
		`, studentID).Scan(&telegramID, &fullName, &startDate, &endDate)

		err := internal.AddToBasin(db, studentID, telegramID, fullName, startDate, endDate)
		if err != nil {
			log.Printf("Ошибка добавления в бассейн: %v", err)
		} else {
			log.Printf("Добавлен в бассейн: %s", fullName)
		}
	}

	// 5. Добавляем обратную связь
	feedbacks := []struct {
		studentID int
		rating    int
		comment   string
	}{
		{studentIDs[0], 5, "Отличная практика! Всё понравилось."},
		{studentIDs[1], 4, "Хорошо, но можно лучше организовать."},
		{studentIDs[2], 5, "Прекрасный опыт!"},
		{studentIDs[4], 3, "Нормально, но были проблемы."},
	}

	for _, f := range feedbacks {
		// Получаем группу студента
		var groupID int
		var groupName string
		db.QueryRow(`
			SELECT gm.group_id, g.name 
			FROM group_members gm 
			JOIN groups g ON gm.group_id = g.id 
			WHERE gm.student_id = ?
		`, f.studentID).Scan(&groupID, &groupName)

		err := internal.SaveFeedback(db, groupID, groupName, f.rating, f.comment)
		if err != nil {
			log.Printf("Ошибка добавления отзыва: %v", err)
		} else {
			log.Printf("Добавлен отзыв от студента %d: %d звезд", f.studentID, f.rating)
		}
	}

	// 6. Формируем группы
	err = internal.FormGroups(db)
	if err != nil {
		log.Printf("Ошибка формирования групп: %v", err)
	} else {
		log.Println("Группы сформированы")
	}

	// 7. Итоговая статистика
	students, _ := internal.GetAllStudents(db)
	groups, _ := internal.GetAllGroups(db)
	feedbacksList, _ := internal.GetAllFeedback(db)
	basinParticipants, _ := internal.GetBasinParticipants(db)

	log.Println("")
	log.Println("========== ИТОГОВАЯ СТАТИСТИКА ==========")
	log.Printf("Студентов: %d", len(students))
	log.Printf("Групп: %d", len(groups))
	log.Printf("Отзывов: %d", len(feedbacksList))
	log.Printf("Участников бассейна: %d", len(basinParticipants))
	log.Println("=========================================")
}
