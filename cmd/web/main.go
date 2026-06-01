package main

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"strconv"
	"text/template"

	tgbotapi "github.com/go-telegram-bot-api/telegram-bot-api/v5"
	"github.com/joho/godotenv"
	"github.com/xuri/excelize/v2"
	"github.com/yourusername/practice-bot/internal"
	_ "modernc.org/sqlite"
)

type StudentView struct {
	ID         int
	TelegramID int64
	FullName   string
	University string
	Course     string
	Direction  string
	Status     string
	StartDate  string
	EndDate    string
	CreatedAt  string
}

var db *sql.DB
var botAPI *tgbotapi.BotAPI

func main() {
	godotenv.Load()

	var err error
	db, err = sql.Open("sqlite", "./practice.db")
	if err != nil {
		log.Fatal(err)
	}
	defer db.Close()

	// Инициализируем бота для массовой рассылки
	token := os.Getenv("TELEGRAM_TOKEN")
	if token != "" {
		botAPI, err = tgbotapi.NewBotAPI(token)
		if err != nil {
			log.Printf("Ошибка инициализации бота для рассылки: %v", err)
		} else {
			log.Printf("Бот для рассылки инициализирован: %s", botAPI.Self.UserName)
		}
	}

	http.HandleFunc("/", dashboardHandler)
	http.HandleFunc("/export", exportHandler)
	http.HandleFunc("/groups", groupsHandler)
	http.HandleFunc("/feedback", feedbackHandler)
	http.HandleFunc("/basin", basinHandler)
	http.HandleFunc("/tasks", tasksHandler)
	http.HandleFunc("/submissions", submissionsHandler)
	http.HandleFunc("/admin_add_task", adminAddTaskHandler)
	http.HandleFunc("/admin_broadcast", adminBroadcastHandler)

	log.Println("Веб-дашборд запущен на http://localhost:8080")
	log.Fatal(http.ListenAndServe(":8080", nil))
}

func dashboardHandler(w http.ResponseWriter, r *http.Request) {
	rows, err := db.Query(`
		SELECT s.id, s.telegram_id, s.encrypted_data, s.status, s.created_at,
		       sd.start_date, sd.end_date
		FROM students s
		LEFT JOIN student_dates sd ON s.id = sd.student_id
		ORDER BY s.created_at DESC
	`)
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	defer rows.Close()

	var students []StudentView

	for rows.Next() {
		var id int
		var telegramID int64
		var encryptedData, status, createdAt string
		var startDate, endDate sql.NullString

		err := rows.Scan(&id, &telegramID, &encryptedData, &status, &createdAt, &startDate, &endDate)
		if err != nil {
			continue
		}

		decrypted, err := internal.Decrypt(encryptedData)
		if err != nil {
			continue
		}

		var data internal.StudentData
		json.Unmarshal([]byte(decrypted), &data)

		sd := ""
		ed := ""
		if startDate.Valid {
			sd = startDate.String
		}
		if endDate.Valid {
			ed = endDate.String
		}

		students = append(students, StudentView{
			ID:         id,
			TelegramID: telegramID,
			FullName:   data.FullName,
			University: data.University,
			Course:     data.Course,
			Direction:  data.Direction,
			Status:     status,
			StartDate:  sd,
			EndDate:    ed,
			CreatedAt:  createdAt,
		})
	}

	tmpl := `<!DOCTYPE html>
<html>
<head>
    <title>Дашборд практики</title>
    <style>
        body { font-family: Arial; margin: 20px; }
        table { border-collapse: collapse; width: 100%; font-size: 14px; }
        th, td { border: 1px solid #ddd; padding: 8px; text-align: left; }
        th { background-color: #4CAF50; color: white; }
        tr:nth-child(even) { background-color: #f2f2f2; }
        .btn { background-color: #008CBA; color: white; padding: 10px; margin: 5px; text-decoration: none; display: inline-block; }
        .btn-red { background-color: #f44336; }
        .date-cell { white-space: nowrap; }
    </style>
</head>
<body>
    <h1>Дашборд практики</h1>
    <p>Всего заявок: {{.Count}}</p>
    <a href="/export" class="btn">Выгрузить Excel</a>
    <a href="/groups" class="btn">Просмотр групп</a>
    <a href="/feedback" class="btn">Обратная связь</a>
    <a href="/basin" class="btn">Участники бассейна</a>
    <a href="/tasks" class="btn">Управление заданиями</a>
    <a href="/submissions" class="btn">Выполнение заданий</a>
    <a href="/admin_broadcast" class="btn">Массовая рассылка</a>
    <br><br>
    <table>
        <thead>
            <tr>
                <th>ID</th>
                <th>Telegram ID</th>
                <th>ФИО</th>
                <th>Вуз</th>
                <th>Курс</th>
                <th>Направление</th>
                <th>Даты практики</th>
                <th>Статус</th>
                <th>Дата заявки</th>
            </tr>
        </thead>
        <tbody>
            {{range .Students}}
            <tr>
                <td>{{.ID}}</td>
                <td>{{.TelegramID}}</td>
                <td>{{.FullName}}</td>
                <td>{{.University}}</td>
                <td>{{.Course}}</td>
                <td>{{.Direction}}</td>
                <td class="date-cell">{{if .StartDate}}{{.StartDate}} - {{.EndDate}}{{else}}Не назначены{{end}}</td>
                <td>{{.Status}}</td>
                <td>{{.CreatedAt}}</td>
            </tr>
            {{end}}
        </tbody>
    </table>
</body>
</html>`

	t := template.Must(template.New("dashboard").Parse(tmpl))

	data := struct {
		Students []StudentView
		Count    int
	}{students, len(students)}

	w.Header().Set("Content-Type", "text/html")
	t.Execute(w, data)
}

func exportHandler(w http.ResponseWriter, r *http.Request) {
	rows, err := db.Query(`
		SELECT s.id, s.telegram_id, s.encrypted_data, s.status, s.created_at,
		       sd.start_date, sd.end_date
		FROM students s
		LEFT JOIN student_dates sd ON s.id = sd.student_id
		ORDER BY s.created_at DESC
	`)
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	defer rows.Close()

	f := excelize.NewFile()
	sheet := "Sheet1"

	headers := []string{"ID", "Telegram ID", "ФИО", "Вуз", "Курс", "Направление", "Дата начала", "Дата окончания", "Статус", "Бассейн", "Дата подачи"}
	for i, h := range headers {
		cell, _ := excelize.CoordinatesToCellName(i+1, 1)
		f.SetCellValue(sheet, cell, h)
	}

	row := 2
	for rows.Next() {
		var id int
		var telegramID int64
		var encryptedData, status, createdAt string
		var startDate, endDate sql.NullString

		rows.Scan(&id, &telegramID, &encryptedData, &status, &createdAt, &startDate, &endDate)

		decrypted, _ := internal.Decrypt(encryptedData)
		var data internal.StudentData
		json.Unmarshal([]byte(decrypted), &data)

		basinFlag := "Нет"
		var basin int
		db.QueryRow("SELECT COALESCE(basin_flag, 0) FROM students WHERE id = ?", id).Scan(&basin)
		if basin == 1 {
			basinFlag = "Да"
		}

		sd := ""
		ed := ""
		if startDate.Valid {
			sd = startDate.String
		}
		if endDate.Valid {
			ed = endDate.String
		}

		f.SetCellValue(sheet, fmt.Sprintf("A%d", row), id)
		f.SetCellValue(sheet, fmt.Sprintf("B%d", row), telegramID)
		f.SetCellValue(sheet, fmt.Sprintf("C%d", row), data.FullName)
		f.SetCellValue(sheet, fmt.Sprintf("D%d", row), data.University)
		f.SetCellValue(sheet, fmt.Sprintf("E%d", row), data.Course)
		f.SetCellValue(sheet, fmt.Sprintf("F%d", row), data.Direction)
		f.SetCellValue(sheet, fmt.Sprintf("G%d", row), sd)
		f.SetCellValue(sheet, fmt.Sprintf("H%d", row), ed)
		f.SetCellValue(sheet, fmt.Sprintf("I%d", row), status)
		f.SetCellValue(sheet, fmt.Sprintf("J%d", row), basinFlag)
		f.SetCellValue(sheet, fmt.Sprintf("K%d", row), createdAt)
		row++
	}

	w.Header().Set("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
	w.Header().Set("Content-Disposition", "attachment; filename=students.xlsx")

	f.Write(w)
}

func groupsHandler(w http.ResponseWriter, r *http.Request) {
	groups, err := internal.GetAllGroups(db)
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}

	tmpl := `<!DOCTYPE html>
<html>
<head>
    <title>Группы</title>
    <style>
        body { font-family: Arial; margin: 20px; }
        table { border-collapse: collapse; width: 100%; }
        th, td { border: 1px solid #ddd; padding: 8px; text-align: left; }
        th { background-color: #4CAF50; color: white; }
        .btn { background-color: #008CBA; color: white; padding: 10px; margin: 5px; text-decoration: none; display: inline-block; }
    </style>
</head>
<body>
    <h1>Группы практики</h1>
    <p>Всего групп: {{.Count}}</p>
    <a href="/" class="btn">Назад к дашборду</a>
    <br><br>
    <table>
        <thead>
            <tr>
                <th>ID</th>
                <th>Название</th>
                <th>Ссылка на кейс</th>
                <th>Дата создания</th>
            </tr>
        </thead>
        <tbody>
            {{range .Groups}}
            <tr>
                <td>{{.ID}}</td>
                <td>{{.Name}}</td>
                <td><a href="{{.CaseLink}}" target="_blank">{{.CaseLink}}</a></td>
                <td>{{.CreatedAt}}</td>
            </tr>
            {{end}}
        </tbody>
    </table>
</body>
</html>`

	t := template.Must(template.New("groups").Parse(tmpl))

	data := struct {
		Groups []internal.Group
		Count  int
	}{groups, len(groups)}

	w.Header().Set("Content-Type", "text/html")
	t.Execute(w, data)
}

func feedbackHandler(w http.ResponseWriter, r *http.Request) {
	feedbacks, err := internal.GetAllFeedback(db)
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}

	stats, err := internal.GetFeedbackStats(db)
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}

	tmpl := `<!DOCTYPE html>
<html>
<head>
    <title>Анонимная обратная связь</title>
    <style>
        body { font-family: Arial; margin: 20px; }
        table { border-collapse: collapse; width: 100%; margin-top: 20px; }
        th, td { border: 1px solid #ddd; padding: 8px; text-align: left; }
        th { background-color: #4CAF50; color: white; }
        .btn { background-color: #008CBA; color: white; padding: 10px; margin: 5px; text-decoration: none; display: inline-block; }
        .stats { background-color: #f2f2f2; padding: 15px; border-radius: 5px; margin-bottom: 20px; }
        .rating-5 { color: green; }
        .rating-4 { color: #8bc34a; }
        .rating-3 { color: orange; }
        .rating-2 { color: #ff9800; }
        .rating-1 { color: red; }
    </style>
</head>
<body>
    <h1>Анонимная обратная связь</h1>
    <a href="/" class="btn">Назад к дашборду</a>
    
    <div class="stats">
        <h3>Статистика</h3>
        <p>Всего отзывов: {{.Stats.total}}</p>
        <p>Средняя оценка: {{printf "%.2f" .Stats.avg_rating}}</p>
        <h4>Распределение оценок:</h4>
        <ul>
            <li class="rating-5">5 звезд: {{index .Stats.rating_counts 5}}</li>
            <li class="rating-4">4 звезды: {{index .Stats.rating_counts 4}}</li>
            <li class="rating-3">3 звезды: {{index .Stats.rating_counts 3}}</li>
            <li class="rating-2">2 звезды: {{index .Stats.rating_counts 2}}</li>
            <li class="rating-1">1 звезда: {{index .Stats.rating_counts 1}}</li>
        </ul>
    </div>
    
    <h3>Все отзывы</h3>
    <table>
        <thead>
            <tr>
                <th>ID</th>
                <th>Группа</th>
                <th>Оценка</th>
                <th>Комментарий</th>
                <th>Дата</th>
            </tr>
        </thead>
        <tbody>
            {{range .Feedbacks}}
            <tr>
                <td>{{.ID}}</td>
                <td>{{.GroupName}}</td>
                <td>{{.Rating}} ★</td>
                <td>{{.Comment}}</td>
                <td>{{.CreatedAt}}</td>
            </tr>
            {{end}}
        </tbody>
    </table>
</body>
</html>`

	t := template.Must(template.New("feedback").Parse(tmpl))

	data := struct {
		Feedbacks []internal.Feedback
		Stats     map[string]interface{}
	}{feedbacks, stats}

	w.Header().Set("Content-Type", "text/html")
	t.Execute(w, data)
}

func basinHandler(w http.ResponseWriter, r *http.Request) {
	participants, err := internal.GetBasinParticipants(db)
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}

	tmpl := `<!DOCTYPE html>
<html>
<head>
    <title>Участники бассейна</title>
    <style>
        body { font-family: Arial; margin: 20px; }
        table { border-collapse: collapse; width: 100%; }
        th, td { border: 1px solid #ddd; padding: 8px; text-align: left; }
        th { background-color: #4CAF50; color: white; }
        .btn { background-color: #008CBA; color: white; padding: 10px; margin: 5px; text-decoration: none; display: inline-block; }
    </style>
</head>
<body>
    <h1>Участники усиленного трека (Практика + Бассейн)</h1>
    <p>Всего: {{.Count}}</p>
    <a href="/" class="btn">Назад к дашборду</a>
    <br><br>
    <table>
        <thead>
            <tr>
                <th>ID</th>
                <th>ФИО</th>
                <th>Даты практики</th>
                <th>Дата записи</th>
            </tr>
        </thead>
        <tbody>
            {{range .Participants}}
            <tr>
                <td>{{.ID}}</td>
                <td>{{.FullName}}</td>
                <td>{{.StartDate}} - {{.EndDate}}</td>
                <td>{{.JoinedAt}}</td>
            </tr>
            {{end}}
        </tbody>
    </table>
</body>
</html>`

	t := template.Must(template.New("basin").Parse(tmpl))

	data := struct {
		Participants []internal.BasinParticipant
		Count        int
	}{participants, len(participants)}

	w.Header().Set("Content-Type", "text/html")
	t.Execute(w, data)
}

func tasksHandler(w http.ResponseWriter, r *http.Request) {
	groups, err := internal.GetAllGroups(db)
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}

	tmpl := `<!DOCTYPE html>
<html>
<head>
    <title>Управление заданиями</title>
    <style>
        body { font-family: Arial; margin: 20px; }
        table { border-collapse: collapse; width: 100%; }
        th, td { border: 1px solid #ddd; padding: 8px; text-align: left; }
        th { background-color: #4CAF50; color: white; }
        .btn { background-color: #008CBA; color: white; padding: 10px; margin: 5px; text-decoration: none; display: inline-block; }
        .form-group { margin-bottom: 10px; }
        input, textarea, select { padding: 5px; width: 300px; }
    </style>
</head>
<body>
    <h1>Управление заданиями</h1>
    <a href="/" class="btn">Назад к дашборду</a>
    <a href="/submissions" class="btn">Просмотр выполнений</a>
    
    <h2>Добавить задание</h2>
    <form method="POST" action="/admin_add_task">
        <div class="form-group">
            <label>Группа:</label>
            <select name="group_id">
                <option value="0">Все группы</option>
                {{range .Groups}}
                <option value="{{.ID}}">{{.Name}}</option>
                {{end}}
            </select>
        </div>
        <div class="form-group">
            <label>Название задания:</label>
            <input type="text" name="title" required>
        </div>
        <div class="form-group">
            <label>Описание:</label>
            <textarea name="description" rows="5" cols="50"></textarea>
        </div>
        <div class="form-group">
            <label>Дедлайн (ГГГГ-ММ-ДД):</label>
            <input type="date" name="deadline">
        </div>
        <button type="submit" class="btn">Добавить задание</button>
    </form>
</body>
</html>`

	t := template.Must(template.New("tasks").Parse(tmpl))

	data := struct {
		Groups []internal.Group
	}{groups}

	w.Header().Set("Content-Type", "text/html")
	t.Execute(w, data)
}

func submissionsHandler(w http.ResponseWriter, r *http.Request) {
	submissions, err := internal.GetAllSubmissions(db)
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}

	tmpl := `<!DOCTYPE html>
<html>
<head>
    <title>Выполнение заданий</title>
    <style>
        body { font-family: Arial; margin: 20px; }
        table { border-collapse: collapse; width: 100%; }
        th, td { border: 1px solid #ddd; padding: 8px; text-align: left; }
        th { background-color: #4CAF50; color: white; }
        .btn { background-color: #008CBA; color: white; padding: 10px; margin: 5px; text-decoration: none; display: inline-block; }
        .status-pending { color: orange; }
        .status-completed { color: green; }
        .status-late { color: red; }
    </style>
</head>
<body>
    <h1>Выполнение заданий</h1>
    <p>Всего отправок: {{.Count}}</p>
    <a href="/" class="btn">Назад к дашборду</a>
    <a href="/tasks" class="btn">Добавить задание</a>
    <br><br>
    <table>
        <thead>
            <tr>
                <th>ID</th>
                <th>Задание</th>
                <th>Студент ID</th>
                <th>Статус</th>
                <th>Ссылка</th>
                <th>Дата сдачи</th>
            </tr>
        </thead>
        <tbody>
            {{range .Submissions}}
            <tr class="status-{{.Status}}">
                <td>{{.ID}}</td>
                <td>{{.TaskID}}</td>
                <td>{{.StudentID}}</td>
                <td>{{if eq .Status "pending"}}⏳ На проверке{{else if eq .Status "completed"}}✅ Принято{{else}}⚠️ С опозданием{{end}}</td>
                <td><a href="{{.Link}}" target="_blank">{{.Link}}</a></td>
                <td>{{.SubmittedAt}}</td>
            </tr>
            {{end}}
        </tbody>
    </table>
</body>
</html>`

	t := template.Must(template.New("submissions").Parse(tmpl))

	data := struct {
		Submissions []internal.TaskSubmission
		Count       int
	}{submissions, len(submissions)}

	w.Header().Set("Content-Type", "text/html")
	t.Execute(w, data)
}

func adminAddTaskHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != "POST" {
		http.Redirect(w, r, "/tasks", 302)
		return
	}

	groupID, _ := strconv.Atoi(r.FormValue("group_id"))
	title := r.FormValue("title")
	description := r.FormValue("description")
	deadline := r.FormValue("deadline")

	err := internal.AddTask(db, groupID, title, description, deadline)
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}

	http.Redirect(w, r, "/tasks", 302)
}

func adminBroadcastHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != "POST" {
		groups, _ := internal.GetAllGroups(db)

		tmpl := `<!DOCTYPE html>
<html>
<head>
    <title>Массовая рассылка</title>
    <style>
        body { font-family: Arial; margin: 20px; }
        .form-group { margin-bottom: 15px; }
        .btn { background-color: #008CBA; color: white; padding: 10px; text-decoration: none; display: inline-block; border: none; cursor: pointer; }
        textarea { width: 100%; padding: 10px; box-sizing: border-box; }
        select { padding: 5px; width: 300px; }
        .info { background-color: #e7f3fe; padding: 10px; border-radius: 5px; margin-bottom: 20px; }
    </style>
</head>
<body>
    <h1>Массовая рассылка</h1>
    <a href="/" class="btn">Назад к дашборду</a>
    <br><br>
    <div class="info">
        <strong>Внимание:</strong> Сообщение будет отправлено всем студентам выбранной группы (или всем, если выбрано "Все студенты").
    </div>
    <form method="POST">
        <div class="form-group">
            <label>Группа:</label>
            <select name="group_id">
                <option value="0">Все студенты</option>
                {{range .Groups}}
                <option value="{{.ID}}">{{.Name}}</option>
                {{end}}
            </select>
        </div>
        <div class="form-group">
            <label>Сообщение:</label>
            <textarea name="message" rows="10" required placeholder="Введите сообщение для рассылки..."></textarea>
        </div>
        <button type="submit" class="btn">Отправить рассылку</button>
    </form>
</body>
</html>`
		t := template.Must(template.New("broadcast").Parse(tmpl))

		data := struct {
			Groups []internal.Group
		}{groups}

		w.Header().Set("Content-Type", "text/html")
		t.Execute(w, data)
		return
	}

	groupID, _ := strconv.Atoi(r.FormValue("group_id"))
	message := r.FormValue("message")

	var rows *sql.Rows
	var err error

	if groupID > 0 {
		// Рассылка конкретной группе
		rows, err = db.Query(`
			SELECT DISTINCT s.telegram_id 
			FROM students s
			JOIN group_members gm ON s.telegram_id = gm.student_id
			WHERE gm.group_id = ?
		`, groupID)
	} else {
		// Рассылка всем студентам
		rows, err = db.Query("SELECT telegram_id FROM students")
	}

	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	defer rows.Close()

	sent := 0
	failed := 0
	for rows.Next() {
		var telegramID int64
		rows.Scan(&telegramID)

		if botAPI != nil {
			msg := tgbotapi.NewMessage(telegramID, message)
			_, err := botAPI.Send(msg)
			if err != nil {
				log.Printf("Ошибка отправки пользователю %d: %v", telegramID, err)
				failed++
			} else {
				sent++
			}
		} else {
			sent++
		}
	}

	w.Header().Set("Content-Type", "text/html")
	w.Write([]byte(fmt.Sprintf(`
        <html>
        <head>
            <title>Рассылка</title>
            <style>
                body { font-family: Arial; margin: 20px; }
                .btn { background-color: #008CBA; color: white; padding: 10px; text-decoration: none; display: inline-block; }
                .success { color: green; }
                .error { color: red; }
            </style>
        </head>
        <body>
            <h1>Рассылка завершена</h1>
            <p class="success"> Успешно отправлено: %d сообщений</p>
            <p class="error"> Ошибок: %d</p>
            <p><strong>Сообщение:</strong></p>
            <pre>%s</pre>
            <br>
            <a href="/" class="btn">Назад к дашборду</a>
            <a href="/admin_broadcast" class="btn">Новая рассылка</a>
        </body>
        </html>
    `, sent, failed, message)))
}
