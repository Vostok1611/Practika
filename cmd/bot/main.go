package main

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"log"
	"os"
	"strconv"
	"strings"
	"time"

	tgbotapi "github.com/go-telegram-bot-api/telegram-bot-api/v5"
	"github.com/joho/godotenv"
	"github.com/yourusername/practice-bot/internal"
)

const (
	StateNone = iota
	StateWaitingFullName
	StateWaitingUniversity
	StateWaitingCourse
	StateWaitingDirection
	StateWaitingDesiredDates
	StateWaitingEmail
	StateWaitingPhone
	StateWaitingConsent
	StateWaitingBasin
	StateWaitingFeedbackRating
	StateWaitingFeedbackComment
)

var userStates = make(map[int64]int)
var userTempData = make(map[int64]map[string]string)

func main() {
	godotenv.Load()
	token := os.Getenv("TELEGRAM_TOKEN")
	if token == "" {
		log.Fatal("TELEGRAM_TOKEN не задан")
	}

	db := internal.InitDB()
	defer db.Close()

	bot, err := tgbotapi.NewBotAPI(token)
	if err != nil {
		log.Fatal(err)
	}

	internal.InitReminderBot(bot)
	internal.StartReminderScheduler(db)

	log.Printf("Бот %s запущен!", bot.Self.UserName)

	updateConfig := tgbotapi.NewUpdate(0)
	updateConfig.Timeout = 60
	updates := bot.GetUpdatesChan(updateConfig)

	for update := range updates {
		if update.Message == nil {
			continue
		}

		chatID := update.Message.Chat.ID
		userID := update.Message.From.ID
		text := update.Message.Text
		state := userStates[userID]

		if text == "/start" {
			userStates[userID] = StateNone
			msg := tgbotapi.NewMessage(chatID, "Привет! Я бот для практики в Школе 21.\n\nКоманды:\n/apply - подать заявку\n/status - проверить статус заявки\n/feedback - оставить отзыв (после практики)\n/tasks - список заданий\n/submit [ID] [ссылка] - сдать задание\n/progress - ваш прогресс\n/groupinfo - информация о группе\n/admin_groups - сформировать группы\n/admin_count - показать количество заявок\n/admin_clear - очистить базу\n/admin_add_slot - добавить слот\n/admin_slots - показать слоты")
			bot.Send(msg)
			continue
		}

		if text == "/apply" {
			slots, _ := internal.GetAvailableSlots(db)
			if len(slots) == 0 {
				msg := tgbotapi.NewMessage(chatID, "В данный момент нет свободных слотов для практики. Пожалуйста, ожидайте, администратор добавит новые даты.")
				bot.Send(msg)
				continue
			}

			userStates[userID] = StateWaitingFullName
			userTempData[userID] = make(map[string]string)
			msg := tgbotapi.NewMessage(chatID, "Давайте подадим заявку!\n\nКак вас зовут? (ФИО полностью)")
			bot.Send(msg)
			continue
		}

		if text == "/status" {
			students, err := internal.GetAllStudents(db)
			if err != nil {
				msg := tgbotapi.NewMessage(chatID, "Ошибка: "+err.Error())
				bot.Send(msg)
				continue
			}

			found := false
			for _, s := range students {
				if s.TelegramID == userID {
					found = true
					group, _, _ := internal.GetStudentGroup(db, userID)
					groupName := "не назначена"
					if group != nil {
						groupName = group.Name
					}

					response := "ВАШ СТАТУС\n\n"
					response += fmt.Sprintf("ФИО: %s\n", s.Data.FullName)
					response += fmt.Sprintf("Вуз: %s\n", s.Data.University)
					response += fmt.Sprintf("Направление: %s\n", s.Data.Direction)
					response += fmt.Sprintf("Статус: %s\n", s.Status)
					response += fmt.Sprintf("Группа: %s\n", groupName)

					// Получаем даты практики
					var startDate, endDate string
					db.QueryRow("SELECT start_date, end_date FROM student_dates WHERE telegram_id = ? ORDER BY id DESC LIMIT 1", userID).Scan(&startDate, &endDate)
					if startDate != "" {
						response += fmt.Sprintf("Даты практики: %s - %s\n", startDate, endDate)
					}

					// Проверяем бассейн
					var basinCount int
					db.QueryRow("SELECT COUNT(*) FROM basin_participants WHERE telegram_id = ?", userID).Scan(&basinCount)
					if basinCount > 0 {
						response += "\n✅ Вы участвуете в усиленном треке (Практика + Бассейн)"
					}

					msg := tgbotapi.NewMessage(chatID, response)
					bot.Send(msg)
					break
				}
			}

			if !found {
				msg := tgbotapi.NewMessage(chatID, "У вас нет активной заявки. Используйте /apply для подачи заявки.")
				bot.Send(msg)
			}
			continue
		}

		if text == "/feedback" {
			var practiceEndDate string
			// Используем date('now') для сравнения с SQLite DATE
			err := db.QueryRow(`
        SELECT end_date FROM student_dates 
        WHERE telegram_id = ? AND date(end_date) < date('now')
        ORDER BY id DESC LIMIT 1
    `, userID).Scan(&practiceEndDate)

			if err != nil {
				msg := tgbotapi.NewMessage(chatID, "Вы ещё не завершили практику или у вас нет активной практики. Обратная связь доступна только после окончания практики.")
				bot.Send(msg)
				continue
			}

			msg := tgbotapi.NewMessage(chatID, "АНОНИМНАЯ ОБРАТНАЯ СВЯЗЬ\n\nПожалуйста, оцените вашу практику от 1 до 5.\n\nНапишите число от 1 до 5:")
			bot.Send(msg)
			userStates[userID] = StateWaitingFeedbackRating
			continue
		}

		if text == "/cancel" {
			delete(userStates, userID)
			delete(userTempData, userID)
			msg := tgbotapi.NewMessage(chatID, "Диалог отменён. Используйте /apply для новой заявки.")
			bot.Send(msg)
			continue
		}

		if text == "/admin_groups" {
			err := internal.FormGroups(db)
			if err != nil {
				msg := tgbotapi.NewMessage(chatID, "Ошибка формирования групп: "+err.Error())
				bot.Send(msg)
				continue
			}
			msg := tgbotapi.NewMessage(chatID, "Группы успешно сформированы!")
			bot.Send(msg)
			continue
		}

		if text == "/admin_count" {
			students, err := internal.GetAllStudents(db)
			if err != nil {
				msg := tgbotapi.NewMessage(chatID, "Ошибка: "+err.Error())
				bot.Send(msg)
				continue
			}
			msg := tgbotapi.NewMessage(chatID, fmt.Sprintf("Всего заявок в базе: %d", len(students)))
			bot.Send(msg)

			for i, s := range students {
				if i >= 5 {
					msg := tgbotapi.NewMessage(chatID, fmt.Sprintf("... и ещё %d заявок", len(students)-5))
					bot.Send(msg)
					break
				}
				msg := tgbotapi.NewMessage(chatID, fmt.Sprintf("%d. %s (%s)", i+1, s.Data.FullName, s.Data.Direction))
				bot.Send(msg)
			}
			continue
		}

		if text == "/admin_clear" {
			tables := []string{"students", "groups", "group_members", "student_dates", "basin_participants", "feedback_anon", "tasks", "task_submissions"}
			for _, table := range tables {
				_, err := db.Exec(fmt.Sprintf("DELETE FROM %s", table))
				if err != nil {
					msg := tgbotapi.NewMessage(chatID, "Ошибка очистки "+table+": "+err.Error())
					bot.Send(msg)
					continue
				}
			}
			_, err := db.Exec("UPDATE practice_slots SET current_students = 0")
			if err != nil {
				msg := tgbotapi.NewMessage(chatID, "Ошибка сброса слотов: "+err.Error())
				bot.Send(msg)
				continue
			}
			msg := tgbotapi.NewMessage(chatID, "База данных очищена.")
			bot.Send(msg)
			continue
		}

		if text == "/admin_slots" {
			slots, err := internal.GetAvailableSlots(db)
			if err != nil {
				msg := tgbotapi.NewMessage(chatID, "Ошибка получения слотов: "+err.Error())
				bot.Send(msg)
				continue
			}

			allSlots, _ := internal.GetAllSlots(db)

			if len(allSlots) == 0 {
				msg := tgbotapi.NewMessage(chatID, "Нет добавленных слотов. Добавьте слот через /admin_add_slot 2026-06-10 2026-06-20 5")
				bot.Send(msg)
				continue
			}

			response := "=== ВСЕ СЛОТЫ ===\n\n"
			for _, s := range allSlots {
				status := ""
				if s.CurrentStudents >= s.MaxStudents {
					status = " (ЗАНЯТ)"
				} else {
					status = fmt.Sprintf(" (СВОБОДНО: %d/%d)", s.MaxStudents-s.CurrentStudents, s.MaxStudents)
				}
				response += fmt.Sprintf("ID: %d | %s - %s%s\n", s.ID, s.StartDate, s.EndDate, status)
			}

			response += "\n=== ТОЛЬКО СВОБОДНЫЕ ===\n"
			if len(slots) == 0 {
				response += "Нет свободных слотов"
			} else {
				for _, s := range slots {
					response += fmt.Sprintf("ID: %d | %s - %s | Свободно: %d/%d\n", s.ID, s.StartDate, s.EndDate, s.MaxStudents-s.CurrentStudents, s.MaxStudents)
				}
			}

			msg := tgbotapi.NewMessage(chatID, response)
			bot.Send(msg)
			continue
		}

		if strings.HasPrefix(text, "/admin_add_slot") {
			parts := strings.Split(text, " ")
			if len(parts) != 4 {
				msg := tgbotapi.NewMessage(chatID, "Формат: /admin_add_slot [ГГГГ-ММ-ДД] [ГГГГ-ММ-ДД] [макс студентов]\nПример: /admin_add_slot 2026-06-10 2026-06-20 5")
				bot.Send(msg)
				continue
			}
			err := internal.AddSlot(db, parts[1], parts[2], parts[3])
			if err != nil {
				msg := tgbotapi.NewMessage(chatID, "Ошибка добавления слота: "+err.Error())
				bot.Send(msg)
				continue
			}
			msg := tgbotapi.NewMessage(chatID, fmt.Sprintf("Слот добавлен: %s - %s, максимум %s человек", parts[1], parts[2], parts[3]))
			bot.Send(msg)
			continue
		}

		if text == "/tasks" {
			group, _, err := internal.GetStudentGroup(db, userID)
			if err != nil || group == nil {
				msg := tgbotapi.NewMessage(chatID, "Вы ещё не распределены в группу. Дождитесь формирования групп.")
				bot.Send(msg)
				continue
			}

			tasks, err := internal.GetTasksForGroup(db, group.ID)
			if err != nil {
				msg := tgbotapi.NewMessage(chatID, "Ошибка получения заданий: "+err.Error())
				bot.Send(msg)
				continue
			}

			if len(tasks) == 0 {
				msg := tgbotapi.NewMessage(chatID, "Нет активных заданий для вашей группы.")
				bot.Send(msg)
				continue
			}

			response := "СПИСОК ЗАДАНИЙ:\n\n"
			for _, t := range tasks {
				response += fmt.Sprintf("Задание %d: %s\n", t.ID, t.Title)
				if t.Description != "" {
					response += fmt.Sprintf("Описание: %s\n", t.Description)
				}
				if t.Deadline != "" {
					response += fmt.Sprintf("Дедлайн: %s\n", t.Deadline)
				}
				response += "---\n"
			}
			response += "\nДля отправки задания используйте:\n/submit [ID задания] [ссылка на GitHub]\n\nПример: /submit 1 https://github.com/username/repo"

			msg := tgbotapi.NewMessage(chatID, response)
			bot.Send(msg)
			continue
		}

		if strings.HasPrefix(text, "/submit") {
			parts := strings.Split(text, " ")
			if len(parts) < 3 {
				msg := tgbotapi.NewMessage(chatID, "Формат: /submit [ID задания] [ссылка на GitHub]\nПример: /submit 1 https://github.com/username/repo")
				bot.Send(msg)
				continue
			}

			taskID, err := strconv.Atoi(parts[1])
			if err != nil {
				msg := tgbotapi.NewMessage(chatID, "Неверный ID задания")
				bot.Send(msg)
				continue
			}

			link := parts[2]
			err = internal.SubmitTask(db, taskID, userID, link)
			if err != nil {
				msg := tgbotapi.NewMessage(chatID, "Ошибка отправки: "+err.Error())
				bot.Send(msg)
				continue
			}

			msg := tgbotapi.NewMessage(chatID, "Задание отправлено на проверку!")
			bot.Send(msg)
			continue
		}

		if text == "/progress" {
			submissions, err := internal.GetTaskSubmissions(db, userID)
			if err != nil {
				msg := tgbotapi.NewMessage(chatID, "Ошибка получения прогресса: "+err.Error())
				bot.Send(msg)
				continue
			}

			if len(submissions) == 0 {
				msg := tgbotapi.NewMessage(chatID, "У вас нет отправленных заданий.")
				bot.Send(msg)
				continue
			}

			response := "ВАШ ПРОГРЕСС:\n\n"
			for _, s := range submissions {
				statusText := "На проверке"
				if s.Status == "completed" {
					statusText = "Принято"
				} else if s.Status == "late" {
					statusText = "Сдано с опозданием"
				}
				response += fmt.Sprintf("Задание %d: %s\n", s.TaskID, statusText)
				response += fmt.Sprintf("Ссылка: %s\n", s.Link)
				response += fmt.Sprintf("Дата сдачи: %s\n", s.SubmittedAt)
				response += "---\n"
			}

			msg := tgbotapi.NewMessage(chatID, response)
			bot.Send(msg)
			continue
		}

		if text == "/groupinfo" {
			group, members, err := internal.GetStudentGroup(db, userID)
			if err != nil || group == nil {
				msg := tgbotapi.NewMessage(chatID, "Вы ещё не распределены в группу. Дождитесь формирования групп.")
				bot.Send(msg)
				continue
			}

			response := "ИНФОРМАЦИЯ О ГРУППЕ\n\n"
			response += fmt.Sprintf("Название: %s\n", group.Name)
			response += fmt.Sprintf("Кейс: %s\n\n", group.CaseLink)
			response += "Участники:\n"

			for _, m := range members {
				var encryptedData string
				db.QueryRow("SELECT encrypted_data FROM students WHERE telegram_id = ?", m).Scan(&encryptedData)
				decrypted, _ := internal.Decrypt(encryptedData)
				var data internal.StudentData
				json.Unmarshal([]byte(decrypted), &data)
				if data.FullName != "" {
					response += fmt.Sprintf("- %s\n", data.FullName)
				} else {
					response += fmt.Sprintf("- Участник %d\n", m)
				}
			}

			msg := tgbotapi.NewMessage(chatID, response)
			bot.Send(msg)
			continue
		}

		switch state {
		case StateWaitingFullName:
			userStates[userID] = StateWaitingUniversity
			userTempData[userID]["fullname"] = text
			msg := tgbotapi.NewMessage(chatID, "Спасибо!\n\nТеперь укажите ваш вуз (например: МГУ)")
			bot.Send(msg)

		case StateWaitingUniversity:
			userStates[userID] = StateWaitingCourse
			userTempData[userID]["university"] = text
			msg := tgbotapi.NewMessage(chatID, "Укажите ваш курс (например: 3 курс)")
			bot.Send(msg)

		case StateWaitingCourse:
			userStates[userID] = StateWaitingDirection
			userTempData[userID]["course"] = text
			msg := tgbotapi.NewMessage(chatID, "Укажите направление подготовки (Программирование, Биоинформатика, Менеджмент, Дизайн)")
			bot.Send(msg)

		case StateWaitingDirection:
			userStates[userID] = StateWaitingDesiredDates
			userTempData[userID]["direction"] = text
			msg := tgbotapi.NewMessage(chatID, "Укажите желаемые даты практики в формате ДД.ММ.ГГГГ - ДД.ММ.ГГГГ\n(например: 10.06.2026 - 20.06.2026)\n\nБудет назначен ближайший свободный слот.")
			bot.Send(msg)

		case StateWaitingDesiredDates:
			userTempData[userID]["desired_dates"] = text
			userStates[userID] = StateWaitingEmail
			msg := tgbotapi.NewMessage(chatID, "Укажите ваш email для связи:")
			bot.Send(msg)

		case StateWaitingEmail:
			userTempData[userID]["email"] = text
			userStates[userID] = StateWaitingPhone
			msg := tgbotapi.NewMessage(chatID, "Укажите ваш номер телефона:")
			bot.Send(msg)

		case StateWaitingPhone:
			userTempData[userID]["phone"] = text
			userStates[userID] = StateWaitingConsent

			msg := tgbotapi.NewMessage(chatID, "СОГЛАСИЕ НА ОБРАБОТКУ ПЕРСОНАЛЬНЫХ ДАННЫХ\n\n"+
				"Я даю согласие на обработку моих персональных данных: ФИО, email, телефон, вуз, курс, направление подготовки.\n\n"+
				"Данные используются только для организации практики и не передаются третьим лицам.\n\n"+
				"Напишите 'СОГЛАСЕН' для продолжения.")
			bot.Send(msg)

		case StateWaitingConsent:
			if strings.ToUpper(text) != "СОГЛАСЕН" {
				msg := tgbotapi.NewMessage(chatID, "Для продолжения необходимо согласие на обработку данных. Напишите 'СОГЛАСЕН'")
				bot.Send(msg)
				continue
			}

			fullName := userTempData[userID]["fullname"]
			university := userTempData[userID]["university"]
			course := userTempData[userID]["course"]
			direction := userTempData[userID]["direction"]
			email := userTempData[userID]["email"]
			phone := userTempData[userID]["phone"]
			desiredDates := userTempData[userID]["desired_dates"]

			// Проверка дублей по email (проверяем до шифрования через отдельную таблицу или логику)
			// Примечание: с шифрованием LIKE не работает. Для учебного проекта пропускаем
			// или добавляем отдельное поле email_hash в БД

			slot, err := internal.AssignNearestSlot(db)
			if err != nil {
				msg := tgbotapi.NewMessage(chatID, "Ошибка назначения даты: "+err.Error()+"\n\nНет свободных слотов. Заявка не сохранена.")
				delete(userTempData, userID)
				bot.Send(msg)
				continue
			}

			if slot == nil {
				msg := tgbotapi.NewMessage(chatID, "Нет свободных слотов для практики. Пожалуйста, ожидайте новые даты.")
				delete(userTempData, userID)
				bot.Send(msg)
				continue
			}

			hasConflict, basinDates := internal.CheckBasinConflict(slot.StartDate, slot.EndDate)

			if hasConflict {
				userTempData[userID]["slot_id"] = fmt.Sprintf("%d", slot.ID)
				userTempData[userID]["slot_start"] = slot.StartDate
				userTempData[userID]["slot_end"] = slot.EndDate
				userTempData[userID]["course"] = course

				msg := tgbotapi.NewMessage(chatID, "ВНИМАНИЕ: Даты практики пересекаются с отборочным интенсивом 'БАССЕЙН' ("+basinDates+")!\n\nВы можете совмещать практику с бассейном (усиленный трек).\nНапишите 'ДА' если хотите участвовать в бассейне, или 'НЕТ' если только практика.")
				bot.Send(msg)

				userStates[userID] = StateWaitingBasin
				continue
			}

			err = saveStudentWithBasin(db, userID, chatID, bot, fullName, university, course, direction, email, phone, desiredDates, slot, false)
			if err != nil {
				msg := tgbotapi.NewMessage(chatID, "Ошибка сохранения заявки: "+err.Error())
				bot.Send(msg)
				continue
			}

			delete(userTempData, userID)
			delete(userStates, userID)

		case StateWaitingBasin:
			wantBasin := strings.ToUpper(text) == "ДА"

			slotID, _ := strconv.Atoi(userTempData[userID]["slot_id"])
			slot := &internal.Slot{
				ID:        slotID,
				StartDate: userTempData[userID]["slot_start"],
				EndDate:   userTempData[userID]["slot_end"],
			}

			fullName := userTempData[userID]["fullname"]
			university := userTempData[userID]["university"]
			course := userTempData[userID]["course"]
			direction := userTempData[userID]["direction"]
			email := userTempData[userID]["email"]
			phone := userTempData[userID]["phone"]
			desiredDates := userTempData[userID]["desired_dates"]

			err := saveStudentWithBasin(db, userID, chatID, bot, fullName, university, course, direction, email, phone, desiredDates, slot, wantBasin)
			if err != nil {
				msg := tgbotapi.NewMessage(chatID, "Ошибка сохранения заявки: "+err.Error())
				bot.Send(msg)
				continue
			}

			if wantBasin {
				msg := tgbotapi.NewMessage(chatID, internal.GetBasinSchedule()+"\n\n"+internal.GetBasinMaterials())
				bot.Send(msg)
			}

			delete(userTempData, userID)
			delete(userStates, userID)

		case StateWaitingFeedbackRating:
			rating, err := strconv.Atoi(text)
			if err != nil || rating < 1 || rating > 5 {
				msg := tgbotapi.NewMessage(chatID, "Пожалуйста, введите число от 1 до 5")
				bot.Send(msg)
				continue
			}

			userTempData[userID] = make(map[string]string)
			userTempData[userID]["rating"] = text
			userStates[userID] = StateWaitingFeedbackComment

			msg := tgbotapi.NewMessage(chatID, "Спасибо! Напишите ваш комментарий или пожелания (можно пропустить, написав 'НЕТ')")
			bot.Send(msg)

		case StateWaitingFeedbackComment:
			rating, _ := strconv.Atoi(userTempData[userID]["rating"])
			comment := text
			if strings.ToUpper(comment) == "НЕТ" {
				comment = ""
			}

			group, _, err := internal.GetStudentGroup(db, userID)
			groupID := 0
			groupName := ""
			if err == nil && group != nil {
				groupID = group.ID
				groupName = group.Name
			}

			err = internal.SaveFeedback(db, groupID, groupName, rating, comment)
			if err != nil {
				msg := tgbotapi.NewMessage(chatID, "Ошибка сохранения обратной связи: "+err.Error())
				bot.Send(msg)
				continue
			}

			delete(userTempData, userID)
			delete(userStates, userID)

			msg := tgbotapi.NewMessage(chatID, "Спасибо за обратную связь! Ваше мнение очень важно для нас.")
			bot.Send(msg)

		default:
			msg := tgbotapi.NewMessage(chatID, "Используйте /apply для подачи заявки.")
			bot.Send(msg)
		}
	}
}

func saveStudentWithBasin(db *sql.DB, userID int64, chatID int64, bot *tgbotapi.BotAPI, fullName, university, course, direction, email, phone, desiredDates string, slot *internal.Slot, wantBasin bool) error {
	err := internal.SaveStudent(db, userID, fullName, university, course, direction, email, phone)
	if err != nil {
		return err
	}

	var studentID int
	db.QueryRow("SELECT id FROM students WHERE telegram_id = ? ORDER BY id DESC LIMIT 1", userID).Scan(&studentID)

	err = internal.SetStudentPracticeDates(db, studentID, userID, fullName, slot.StartDate, slot.EndDate)
	if err != nil {
		return err
	}

	if wantBasin {
		err = internal.AddToBasin(db, studentID, userID, fullName, slot.StartDate, slot.EndDate)
		if err != nil {
			return err
		}
	}

	// Исправление даты напоминания
	startDateObj, err := time.Parse("2006-01-02", slot.StartDate)
	if err != nil {
		// Если не парсится, пробуем ISO формат
		startDateObj, _ = time.Parse(time.RFC3339, slot.StartDate)
	}
	reminderDate := startDateObj.AddDate(0, 0, -3)

	basinText := ""
	if wantBasin {
		basinText = "\n\n🏊 ВЫ УЧАСТВУЕТЕ В УСИЛЕННОМ ТРЕКЕ: ПРАКТИКА + БАССЕЙН"
	}

	response := "✅ ЗАЯВКА ПРИНЯТА\n\n"
	response += "📋 Ваши данные:\n"
	response += "👤 ФИО: " + fullName + "\n"
	response += "🎓 Вуз: " + university + "\n"
	response += "📚 Курс: " + course + "\n"
	response += "💼 Направление: " + direction + "\n"
	response += "📧 Email: " + email + "\n"
	response += "📱 Телефон: " + phone + "\n"
	response += "📅 Желаемые даты: " + desiredDates + "\n\n"
	response += "🎯 НАЗНАЧЕНА ДАТА ПРАКТИКИ:\n"
	response += "📆 " + formatDate(slot.StartDate) + " - " + formatDate(slot.EndDate) + "\n\n"
	response += "📍 Адрес: г. Уфа, ул. Заки Валиди, 32/2б\n"
	response += "🔗 Ссылка на регистрацию: https://21-school.ru/\n\n"
	response += "⏰ Напоминание придёт " + reminderDate.Format("02.01.2006") + basinText + "\n\n"
	response += "👥 Ожидайте формирования групп. Уведомления будут приходить в этот чат."

	msg := tgbotapi.NewMessage(chatID, response)
	bot.Send(msg)

	return nil
}

// Вспомогательная функция для форматирования дат в боте
func formatDate(dateStr string) string {
	if dateStr == "" {
		return ""
	}
	formats := []string{
		"2006-01-02T15:04:05Z",
		"2006-01-02T15:04:05.000Z",
		"2006-01-02 15:04:05",
		"2006-01-02",
	}
	for _, f := range formats {
		if t, err := time.Parse(f, dateStr); err == nil {
			return t.Format("02.01.2006")
		}
	}
	return dateStr
}
