package main

import (
	"database/sql"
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
			msg := tgbotapi.NewMessage(chatID, "Привет! Я бот для практики в Школе 21.\n\nКоманды:\n/apply - подать заявку\n/feedback - оставить отзыв (после практики)\n/admin_groups - сформировать группы\n/admin_count - показать количество заявок\n/admin_clear - очистить базу\n/admin_add_slot - добавить слот\n/admin_slots - показать слоты")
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

		if text == "/feedback" {
			var practiceEndDate string
			err := db.QueryRow(`
				SELECT end_date FROM student_dates 
				WHERE telegram_id = ? AND end_date < date('now')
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
			_, err := db.Exec("DELETE FROM students")
			if err != nil {
				msg := tgbotapi.NewMessage(chatID, "Ошибка очистки: "+err.Error())
				bot.Send(msg)
				continue
			}
			_, err = db.Exec("DELETE FROM groups")
			if err != nil {
				msg := tgbotapi.NewMessage(chatID, "Ошибка очистки групп: "+err.Error())
				bot.Send(msg)
				continue
			}
			_, err = db.Exec("DELETE FROM group_members")
			if err != nil {
				msg := tgbotapi.NewMessage(chatID, "Ошибка очистки участников: "+err.Error())
				bot.Send(msg)
				continue
			}
			_, err = db.Exec("DELETE FROM student_dates")
			if err != nil {
				msg := tgbotapi.NewMessage(chatID, "Ошибка очистки дат: "+err.Error())
				bot.Send(msg)
				continue
			}
			_, err = db.Exec("DELETE FROM basin_participants")
			if err != nil {
				msg := tgbotapi.NewMessage(chatID, "Ошибка очистки бассейна: "+err.Error())
				bot.Send(msg)
				continue
			}
			_, err = db.Exec("DELETE FROM feedback_anon")
			if err != nil {
				msg := tgbotapi.NewMessage(chatID, "Ошибка очистки обратной связи: "+err.Error())
				bot.Send(msg)
				continue
			}
			_, err = db.Exec("UPDATE practice_slots SET current_students = 0")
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

		switch state {
		case StateWaitingFullName:
			userStates[userID] = StateWaitingUniversity
			userTempData[userID]["fullname"] = text
			msg := tgbotapi.NewMessage(chatID, "Спасибо!\n\nТеперь укажите ваш вуз и курс (например: МГУ, 3 курс)")
			bot.Send(msg)

		case StateWaitingUniversity:
			userStates[userID] = StateWaitingCourse
			userTempData[userID]["university"] = text
			msg := tgbotapi.NewMessage(chatID, "Укажите направление подготовки (Программирование, Биоинформатика, Менеджмент, Дизайн)")
			bot.Send(msg)

		case StateWaitingCourse:
			userStates[userID] = StateWaitingDirection
			userTempData[userID]["course"] = text
			msg := tgbotapi.NewMessage(chatID, "Укажите желаемые даты практики в формате ДД.ММ.ГГГГ - ДД.ММ.ГГГГ\n(например: 10.06.2026 - 20.06.2026)\n\nБудет назначен ближайший свободный слот.")
			bot.Send(msg)

		case StateWaitingDirection:
			userTempData[userID]["desired_dates"] = text
			userStates[userID] = StateWaitingConsent

			msg := tgbotapi.NewMessage(chatID, "СОГЛАСИЕ НА ОБРАБОТКУ ПЕРСОНАЛЬНЫХ ДАННЫХ\n\n"+
				"Я даю согласие на обработку моих персональных данных: ФИО, вуз, курс, направление подготовки.\n\n"+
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
			desiredDates := userTempData[userID]["desired_dates"]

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
				userTempData[userID]["fullname"] = fullName
				userTempData[userID]["university"] = university
				userTempData[userID]["course"] = course
				userTempData[userID]["desired_dates"] = desiredDates

				msg := tgbotapi.NewMessage(chatID, "ВНИМАНИЕ: Даты практики пересекаются с отборочным интенсивом 'БАССЕЙН' ("+basinDates+")!\n\nВы можете совмещать практику с бассейном (усиленный трек).\nНапишите 'ДА' если хотите участвовать в бассейне, или 'НЕТ' если только практика.")
				bot.Send(msg)

				userStates[userID] = StateWaitingBasin
				continue
			}

			err = saveStudentWithBasin(db, userID, chatID, bot, fullName, university, course, desiredDates, slot, false)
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
			desiredDates := userTempData[userID]["desired_dates"]

			err := saveStudentWithBasin(db, userID, chatID, bot, fullName, university, course, desiredDates, slot, wantBasin)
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

func saveStudentWithBasin(db *sql.DB, userID int64, chatID int64, bot *tgbotapi.BotAPI, fullName, university, course, desiredDates string, slot *internal.Slot, wantBasin bool) error {
	err := internal.SaveStudent(db, userID, fullName, university, course, "")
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

	startDateObj, _ := time.Parse("2006-01-02", slot.StartDate)
	reminderDate := startDateObj.AddDate(0, 0, -3)

	basinText := ""
	if wantBasin {
		basinText = "\n\nВЫ УЧАСТУЕТЕ В УСИЛЕННОМ ТРЕКЕ: ПРАКТИКА + БАССЕЙН"
	}

	response := "ЗАЯВКА ПРИНЯТА\n\n"
	response += "Ваши данные:\n"
	response += "ФИО: " + fullName + "\n"
	response += "Вуз и курс: " + university + "\n"
	response += "Направление: " + course + "\n"
	response += "Желаемые даты: " + desiredDates + "\n\n"
	response += "НАЗНАЧЕНА ДАТА ПРАКТИКИ: " + slot.StartDate + "\n\n"
	response += "Адрес: г. Уфа, ул. Заки Валиди, 32/2б\n"
	response += "Ссылка на регистрацию: https://21-school.ru/\n\n"
	response += "Напоминание придёт " + reminderDate.Format("02.01.2006") + basinText + "\n\n"
	response += "Ожидайте формирования групп. Уведомления будут приходить в этот чат."

	msg := tgbotapi.NewMessage(chatID, response)
	bot.Send(msg)

	return nil
}
