package internal

import (
	"database/sql"
	"log"
	"time"

	tgbotapi "github.com/go-telegram-bot-api/telegram-bot-api/v5"
	"github.com/robfig/cron/v3"
)

var botInstance *tgbotapi.BotAPI

func InitReminderBot(bot *tgbotapi.BotAPI) {
	botInstance = bot
}

func StartReminderScheduler(db *sql.DB) {
	c := cron.New()

	c.AddFunc("0 9 * * *", func() {
		checkReminders(db)
	})

	c.Start()
	log.Println("Планировщик напоминаний запущен")
}

func checkReminders(db *sql.DB) {
	today := time.Now()

	rows, err := db.Query(`
        SELECT telegram_id, full_name, start_date, reminder_3days_sent, reminder_first_day_sent
        FROM student_dates
        WHERE start_date IS NOT NULL
    `)
	if err != nil {
		log.Println("Ошибка получения студентов для напоминаний:", err)
		return
	}
	defer rows.Close()

	for rows.Next() {
		var telegramID int64
		var fullName string
		var startDateStr string
		var reminder3DaysSent, reminderFirstDaySent bool

		err := rows.Scan(&telegramID, &fullName, &startDateStr, &reminder3DaysSent, &reminderFirstDaySent)
		if err != nil {
			continue
		}

		startDate, err := time.Parse("2006-01-02", startDateStr)
		if err != nil {
			continue
		}

		daysUntilStart := int(startDate.Sub(today).Hours() / 24)

		if daysUntilStart == 3 && !reminder3DaysSent {
			sendReminder3Days(telegramID, fullName, startDate)
			db.Exec("UPDATE student_dates SET reminder_3days_sent = 1 WHERE telegram_id = ?", telegramID)
		}

		if daysUntilStart == 0 && !reminderFirstDaySent {
			sendReminderFirstDay(telegramID, fullName, startDate)
			db.Exec("UPDATE student_dates SET reminder_first_day_sent = 1 WHERE telegram_id = ?", telegramID)
		}
	}
}

func sendReminder3Days(telegramID int64, fullName string, startDate time.Time) {
	if botInstance == nil {
		return
	}

	message := "НАПОМИНАНИЕ\n\n"
	message += "Уважаемый(ая) " + fullName + "!\n\n"
	message += "Через 3 дня начинается ваша практика в Школе 21.\n\n"
	message += "Что нужно подготовить:\n"
	message += "- Паспорт для оформления пропуска\n"
	message += "- Удобную одежду и обувь\n"
	message += "- Ноутбук\n"
	message += "- Зарядное устройство\n\n"
	message += "Адрес: г. Уфа, ул. Заки Валиди, 32/2б\n\n"
	message += "Дата начала: " + startDate.Format("02.01.2006") + "\n\n"
	message += "По всем вопросам пишите организатору."

	msg := tgbotapi.NewMessage(telegramID, message)
	botInstance.Send(msg)
	log.Printf("Отправлено напоминание за 3 дня пользователю %d", telegramID)
}

func sendReminderFirstDay(telegramID int64, fullName string, startDate time.Time) {
	if botInstance == nil {
		return
	}

	message := "СЕГОДНЯ ПЕРВЫЙ ДЕНЬ ПРАКТИКИ!\n\n"
	message += "Уважаемый(ая) " + fullName + "!\n\n"
	message += "Практика начинается сегодня!\n\n"
	message += "Пройдите регистрацию по ссылке:\n"
	message += "https://forms.example.com/register\n\n"
	message += "Ознакомьтесь с правилами практики:\n"
	message += "https://youtu.be/example\n\n"
	message += "Ваши задачи на период практики будут доступны в этом боте.\n\n"
	message += "Удачи!"

	msg := tgbotapi.NewMessage(telegramID, message)
	botInstance.Send(msg)
	log.Printf("Отправлено напоминание в первый день пользователю %d", telegramID)
}

func SetStudentPracticeDates(db *sql.DB, studentID int, telegramID int64, fullName string, startDate, endDate string) error {
	var count int
	err := db.QueryRow("SELECT COUNT(*) FROM student_dates WHERE student_id = ?", studentID).Scan(&count)
	if err != nil {
		return err
	}

	if count > 0 {
		_, err = db.Exec(`
            UPDATE student_dates 
            SET start_date = ?, end_date = ?, reminder_3days_sent = 0, reminder_first_day_sent = 0
            WHERE student_id = ?
        `, startDate, endDate, studentID)
	} else {
		_, err = db.Exec(`
            INSERT INTO student_dates (student_id, telegram_id, full_name, start_date, end_date)
            VALUES (?, ?, ?, ?, ?)
        `, studentID, telegramID, fullName, startDate, endDate)
	}
	return err
}
