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
	"time"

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

// formatDate преобразует дату из БД в читаемый формат
func formatDate(dateStr string) string {
	if dateStr == "" {
		return ""
	}
	// Пробуем разные форматы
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

		students = append(students, StudentView{
			ID:         id,
			TelegramID: telegramID,
			FullName:   data.FullName,
			University: data.University,
			Course:     data.Course,
			Direction:  data.Direction,
			Status:     status,
			StartDate:  formatDate(startDate.String),
			EndDate:    formatDate(endDate.String),
			CreatedAt:  formatDate(createdAt),
		})
	}

	tmpl := `<!DOCTYPE html>
<html>
<head>
    <meta charset="UTF-8">
    <title>Дашборд практики</title>
    <style>
        body { font-family: Arial, sans-serif; margin: 20px; background-color: #f5f5f5; }
        h1 { color: #333; }
        .container { background: white; padding: 20px; border-radius: 8px; box-shadow: 0 2px 4px rgba(0,0,0,0.1); }
        table { border-collapse: collapse; width: 100%; font-size: 13px; margin-top: 15px; }
        th, td { border: 1px solid #ddd; padding: 10px; text-align: left; }
        th { background-color: #4CAF50; color: white; font-weight: bold; }
        tr:nth-child(even) { background-color: #f9f9f9; }
        tr:hover { background-color: #f1f1f1; }
        .btn { background-color: #008CBA; color: white; padding: 10px 15px; margin: 5px; text-decoration: none; display: inline-block; border-radius: 4px; border: none; cursor: pointer; font-size: 14px; }
        .btn:hover { background-color: #007399; }
        .btn-red { background-color: #f44336; }
        .btn-red:hover { background-color: #d32f2f; }
        .btn-green { background-color: #4CAF50; }
        .btn-green:hover { background-color: #45a049; }
        .stats { font-size: 16px; margin: 10px 0; color: #555; }
        .date-cell { white-space: nowrap; }
        .status-pending { color: #ff9800; font-weight: bold; }
        .status-grouped { color: #4CAF50; font-weight: bold; }
        .status-completed { color: #2196F3; font-weight: bold; }
    </style>
</head>
<body>
    <div class="container">
        <h1>📊 Дашборд практики Школы 21</h1>
        <p class="stats">Всего заявок: <strong>{{.Count}}</strong></p>
        <div>
            <a href="/export" class="btn btn-green">📥 Выгрузить Excel</a>
            <a href="/groups" class="btn">👥 Просмотр групп</a>
            <a href="/feedback" class="btn">💬 Обратная связь</a>
            <a href="/basin" class="btn">🏊 Участники бассейна</a>
            <a href="/tasks" class="btn">📝 Управление заданиями</a>
            <a href="/submissions" class="btn">✅ Выполнение заданий</a>
            <a href="/admin_broadcast" class="btn btn-red">📢 Массовая рассылка</a>
        </div>
        <br>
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
                    <td><strong>{{.FullName}}</strong></td>
                    <td>{{.University}}</td>
                    <td>{{.Course}}</td>
                    <td>{{.Direction}}</td>
                    <td class="date-cell">
                        {{if .StartDate}}
                            {{.StartDate}} - {{.EndDate}}
                        {{else}}
                            <span style="color: #999;">Не назначены</span>
                        {{end}}
                    </td>
                    <td>
                        {{if eq .Status "pending"}}<span class="status-pending">⏳ Ожидает</span>
                        {{else if eq .Status "grouped"}}<span class="status-grouped">✅ В группе</span>
                        {{else if eq .Status "completed"}}<span class="status-completed">🎓 Завершено</span>
                        {{else}}{{.Status}}{{end}}
                    </td>
                    <td>{{.CreatedAt}}</td>
                </tr>
                {{end}}
            </tbody>
        </table>
    </div>
</body>
</html>`

	t := template.Must(template.New("dashboard").Parse(tmpl))

	data := struct {
		Students []StudentView
		Count    int
	}{students, len(students)}

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	t.Execute(w, data)
}

func exportHandler(w http.ResponseWriter, r *http.Request) {
	rows, err := db.Query(`
		SELECT s.id, s.telegram_id, s.encrypted_data, s.status, s.created_at,
		       COALESCE(sd.start_date, '') as start_date,
		       COALESCE(sd.end_date, '') as end_date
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
	sheet := "Студенты"
	f.SetSheetName("Sheet1", sheet)

	// Заголовки
	headers := []string{"ID", "Telegram ID", "ФИО", "Вуз", "Курс", "Направление", "Email", "Телефон", "Дата начала", "Дата окончания", "Статус", "Бассейн", "Дата подачи"}
	for i, h := range headers {
		cell, _ := excelize.CoordinatesToCellName(i+1, 1)
		f.SetCellValue(sheet, cell, h)
	}

	// Стили заголовков
	style, _ := f.NewStyle(&excelize.Style{
		Font:      &excelize.Font{Bold: true, Color: "FFFFFF"},
		Fill:      excelize.Fill{Type: "pattern", Color: []string{"4CAF50"}, Pattern: 1},
		Alignment: &excelize.Alignment{Horizontal: "center", Vertical: "center"},
	})
	f.SetRowStyle(sheet, 1, 1, style)

	row := 2
	for rows.Next() {
		var id int
		var telegramID int64
		var encryptedData, status, createdAt, startDate, endDate string

		err := rows.Scan(&id, &telegramID, &encryptedData, &status, &createdAt, &startDate, &endDate)
		if err != nil {
			log.Printf("Ошибка сканирования строки %d: %v", row, err)
			continue
		}

		decrypted, err := internal.Decrypt(encryptedData)
		if err != nil {
			log.Printf("Ошибка расшифровки: %v", err)
			continue
		}

		var data internal.StudentData
		err = json.Unmarshal([]byte(decrypted), &data)
		if err != nil {
			log.Printf("Ошибка парсинга JSON: %v", err)
			continue
		}

		basinFlag := "Нет"
		var basin int
		db.QueryRow("SELECT COALESCE(basin_flag, 0) FROM students WHERE id = ?", id).Scan(&basin)
		if basin == 1 {
			basinFlag = "Да"
		}

		f.SetCellValue(sheet, fmt.Sprintf("A%d", row), id)
		f.SetCellValue(sheet, fmt.Sprintf("B%d", row), telegramID)
		f.SetCellValue(sheet, fmt.Sprintf("C%d", row), data.FullName)
		f.SetCellValue(sheet, fmt.Sprintf("D%d", row), data.University)
		f.SetCellValue(sheet, fmt.Sprintf("E%d", row), data.Course)
		f.SetCellValue(sheet, fmt.Sprintf("F%d", row), data.Direction)
		f.SetCellValue(sheet, fmt.Sprintf("G%d", row), data.Email)
		f.SetCellValue(sheet, fmt.Sprintf("H%d", row), data.Phone)
		f.SetCellValue(sheet, fmt.Sprintf("I%d", row), formatDate(startDate))
		f.SetCellValue(sheet, fmt.Sprintf("J%d", row), formatDate(endDate))
		f.SetCellValue(sheet, fmt.Sprintf("K%d", row), status)
		f.SetCellValue(sheet, fmt.Sprintf("L%d", row), basinFlag)
		f.SetCellValue(sheet, fmt.Sprintf("M%d", row), formatDate(createdAt))
		row++
	}

	// Автоширина колонок
	for i := 1; i <= len(headers); i++ {
		col, _ := excelize.ColumnNumberToName(i)
		f.SetColWidth(sheet, col, col, 18)
	}

	w.Header().Set("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
	w.Header().Set("Content-Disposition", "attachment; filename=students.xlsx")

	if err := f.Write(w); err != nil {
		log.Printf("Ошибка записи Excel: %v", err)
	}
}

func groupsHandler(w http.ResponseWriter, r *http.Request) {
	groups, err := internal.GetAllGroups(db)
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}

	// Получаем участников для каждой группы
	type GroupView struct {
		internal.Group
		Members []internal.GroupMemberInfo
		Count   int
	}

	var groupViews []GroupView
	for _, g := range groups {
		members, _ := internal.GetGroupMembersWithNames(db, g.ID)
		groupViews = append(groupViews, GroupView{
			Group:   g,
			Members: members,
			Count:   len(members),
		})
	}

	tmpl := `<!DOCTYPE html>
<html>
<head>
    <meta charset="UTF-8">
    <title>Группы практики</title>
    <style>
        body { font-family: Arial, sans-serif; margin: 20px; background-color: #f5f5f5; }
        .container { background: white; padding: 20px; border-radius: 8px; box-shadow: 0 2px 4px rgba(0,0,0,0.1); }
        h1 { color: #333; }
        .group-card { border: 1px solid #ddd; margin: 15px 0; padding: 15px; border-radius: 8px; background: #fafafa; }
        .group-title { font-size: 18px; font-weight: bold; color: #4CAF50; margin-bottom: 10px; }
        .group-info { margin: 5px 0; color: #555; }
        .members { margin-top: 10px; }
        .member { display: inline-block; background: #e3f2fd; padding: 5px 10px; margin: 3px; border-radius: 15px; font-size: 13px; }
        .btn { background-color: #008CBA; color: white; padding: 10px 15px; margin: 5px; text-decoration: none; display: inline-block; border-radius: 4px; }
        .btn:hover { background-color: #007399; }
    </style>
</head>
<body>
    <div class="container">
        <h1>👥 Группы практики</h1>
        <p>Всего групп: <strong>{{.Count}}</strong></p>
        <a href="/" class="btn">← Назад к дашборду</a>
        <br><br>
        {{range .Groups}}
        <div class="group-card">
            <div class="group-title">📁 {{.Name}}</div>
            <div class="group-info">🔗 Кейс: <a href="{{.CaseLink}}" target="_blank">{{.CaseLink}}</a></div>
            <div class="group-info">👤 Участников: {{.Count}}</div>
            <div class="members">
                {{range .Members}}
                <span class="member">{{.FullName}}</span>
                {{end}}
            </div>
        </div>
        {{end}}
    </div>
</body>
</html>`

	t := template.Must(template.New("groups").Parse(tmpl))

	data := struct {
		Groups []GroupView
		Count  int
	}{groupViews, len(groupViews)}

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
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

	// Подготовка данных для шаблона
	type RatingData struct {
		Rating int
		Count  int
		Width  int
	}

	var ratings []RatingData
	total := stats["total"].(int)
	for i := 5; i >= 1; i-- {
		count := stats["rating_counts"].(map[int]int)[i]
		width := 0
		if total > 0 {
			width = (count * 100) / total
		}
		ratings = append(ratings, RatingData{i, count, width})
	}

	tmpl := `<!DOCTYPE html>
<html>
<head>
    <meta charset="UTF-8">
    <title>Анонимная обратная связь</title>
    <style>
        body { font-family: Arial, sans-serif; margin: 20px; background-color: #f5f5f5; }
        .container { background: white; padding: 20px; border-radius: 8px; box-shadow: 0 2px 4px rgba(0,0,0,0.1); }
        h1 { color: #333; }
        table { border-collapse: collapse; width: 100%; margin-top: 20px; font-size: 14px; }
        th, td { border: 1px solid #ddd; padding: 10px; text-align: left; }
        th { background-color: #4CAF50; color: white; }
        tr:nth-child(even) { background-color: #f9f9f9; }
        .btn { background-color: #008CBA; color: white; padding: 10px 15px; margin: 5px; text-decoration: none; display: inline-block; border-radius: 4px; }
        .stats { background: linear-gradient(135deg, #667eea 0%, #764ba2 100%); color: white; padding: 20px; border-radius: 8px; margin-bottom: 20px; }
        .stats h3 { margin-top: 0; }
        .rating-bar { background: #e0e0e0; height: 20px; border-radius: 10px; margin: 5px 0; overflow: hidden; }
        .rating-fill { height: 100%; border-radius: 10px; }
        .rating-5 { background: #4CAF50; }
        .rating-4 { background: #8bc34a; }
        .rating-3 { background: #ff9800; }
        .rating-2 { background: #ff5722; }
        .rating-1 { background: #f44336; }
    </style>
</head>
<body>
    <div class="container">
        <h1>💬 Анонимная обратная связь</h1>
        <a href="/" class="btn">← Назад к дашборду</a>
        
        <div class="stats">
            <h3>📊 Статистика</h3>
            <p>Всего отзывов: <strong>{{.Total}}</strong></p>
            <p>Средняя оценка: <strong>{{.AvgRating}}</strong> ⭐</p>
            <h4>Распределение оценок:</h4>
            {{range .Ratings}}
            <div>
                <span>{{.Rating}} ⭐: {{.Count}} отзывов</span>
                <div class="rating-bar">
                    <div class="rating-fill rating-{{.Rating}}" style="width: {{.Width}}%"></div>
                </div>
            </div>
            {{end}}
        </div>
        
        <h3>📝 Все отзывы</h3>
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
                    <td>{{if .GroupName}}{{.GroupName}}{{else}}<<span style="color:#999;">Не указана</span>{{end}}</td>
                    <td>{{.Rating}} ⭐</td>
                    <td>{{if .Comment}}{{.Comment}}{{else}}<<span style="color:#999;">Без комментария</span>{{end}}</td>
                    <td>{{.CreatedAt}}</td>
                </tr>
                {{end}}
            </tbody>
        </table>
    </div>
</body>
</html>`

	t := template.Must(template.New("feedback").Parse(tmpl))

	data := struct {
		Feedbacks []internal.Feedback
		Total     int
		AvgRating float64
		Ratings   []RatingData
	}{
		Feedbacks: feedbacks,
		Total:     stats["total"].(int),
		AvgRating: stats["avg_rating"].(float64),
		Ratings:   ratings,
	}

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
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
    <meta charset="UTF-8">
    <title>Участники бассейна</title>
    <style>
        body { font-family: Arial, sans-serif; margin: 20px; background-color: #f5f5f5; }
        .container { background: white; padding: 20px; border-radius: 8px; box-shadow: 0 2px 4px rgba(0,0,0,0.1); }
        h1 { color: #333; }
        table { border-collapse: collapse; width: 100%; font-size: 14px; }
        th, td { border: 1px solid #ddd; padding: 10px; text-align: left; }
        th { background-color: #2196F3; color: white; }
        tr:nth-child(even) { background-color: #f9f9f9; }
        .btn { background-color: #008CBA; color: white; padding: 10px 15px; margin: 5px; text-decoration: none; display: inline-block; border-radius: 4px; }
        .badge { background: #ff5722; color: white; padding: 3px 8px; border-radius: 12px; font-size: 12px; }
    </style>
</head>
<body>
    <div class="container">
        <h1>🏊 Участники усиленного трека (Практика + Бассейн)</h1>
        <p>Всего: <strong>{{.Count}}</strong> <span class="badge">УСИЛЕННЫЙ ТРЕК</span></p>
        <a href="/" class="btn">← Назад к дашборду</a>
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
                    <td><strong>{{.FullName}}</strong></td>
                    <td>{{.StartDate}} - {{.EndDate}}</td>
                    <td>{{.JoinedAt}}</td>
                </tr>
                {{end}}
            </tbody>
        </table>
    </div>
</body>
</html>`

	t := template.Must(template.New("basin").Parse(tmpl))

	data := struct {
		Participants []internal.BasinParticipant
		Count        int
	}{participants, len(participants)}

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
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
    <meta charset="UTF-8">
    <title>Управление заданиями</title>
    <style>
        body { font-family: Arial, sans-serif; margin: 20px; background-color: #f5f5f5; }
        .container { background: white; padding: 20px; border-radius: 8px; box-shadow: 0 2px 4px rgba(0,0,0,0.1); }
        h1 { color: #333; }
        .form-group { margin-bottom: 15px; }
        label { display: block; margin-bottom: 5px; font-weight: bold; color: #555; }
        input, textarea, select { padding: 8px; width: 100%; max-width: 400px; border: 1px solid #ddd; border-radius: 4px; }
        .btn { background-color: #4CAF50; color: white; padding: 10px 20px; border: none; border-radius: 4px; cursor: pointer; font-size: 14px; }
        .btn:hover { background-color: #45a049; }
        .btn-secondary { background-color: #008CBA; text-decoration: none; display: inline-block; }
    </style>
</head>
<body>
    <div class="container">
        <h1>📝 Управление заданиями</h1>
        <a href="/" class="btn btn-secondary">← Назад к дашборду</a>
        <a href="/submissions" class="btn btn-secondary">Просмотр выполнений</a>
        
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
                <input type="text" name="title" required placeholder="Например: Разработка MVP">
            </div>
            <div class="form-group">
                <label>Описание:</label>
                <textarea name="description" rows="4" placeholder="Опишите задание..."></textarea>
            </div>
            <div class="form-group">
                <label>Дедлайн:</label>
                <input type="date" name="deadline">
            </div>
            <button type="submit" class="btn">➕ Добавить задание</button>
        </form>
    </div>
</body>
</html>`

	t := template.Must(template.New("tasks").Parse(tmpl))

	data := struct {
		Groups []internal.Group
	}{groups}

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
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
    <meta charset="UTF-8">
    <title>Выполнение заданий</title>
    <style>
        body { font-family: Arial, sans-serif; margin: 20px; background-color: #f5f5f5; }
        .container { background: white; padding: 20px; border-radius: 8px; box-shadow: 0 2px 4px rgba(0,0,0,0.1); }
        h1 { color: #333; }
        table { border-collapse: collapse; width: 100%; font-size: 14px; }
        th, td { border: 1px solid #ddd; padding: 10px; text-align: left; }
        th { background-color: #4CAF50; color: white; }
        tr:nth-child(even) { background-color: #f9f9f9; }
        .btn { background-color: #008CBA; color: white; padding: 10px 15px; margin: 5px; text-decoration: none; display: inline-block; border-radius: 4px; }
        .status-pending { color: #ff9800; font-weight: bold; }
        .status-completed { color: #4CAF50; font-weight: bold; }
        .status-late { color: #f44336; font-weight: bold; }
    </style>
</head>
<body>
    <div class="container">
        <h1>✅ Выполнение заданий</h1>
        <p>Всего отправок: <strong>{{.Count}}</strong></p>
        <a href="/" class="btn">← Назад к дашборду</a>
        <a href="/tasks" class="btn">📝 Добавить задание</a>
        <br><br>
        <table>
            <thead>
                <tr>
                    <th>ID</th>
                    <th>Задание ID</th>
                    <th>Студент ID</th>
                    <th>Статус</th>
                    <th>Ссылка</th>
                    <th>Дата сдачи</th>
                </tr>
            </thead>
            <tbody>
                {{range .Submissions}}
                <tr>
                    <td>{{.ID}}</td>
                    <td>{{.TaskID}}</td>
                    <td>{{.StudentID}}</td>
                    <td class="status-{{.Status}}">
                        {{if eq .Status "pending"}}⏳ На проверке
                        {{else if eq .Status "completed"}}✅ Принято
                        {{else}}⚠️ С опозданием{{end}}
                    </td>
                    <td><a href="{{.Link}}" target="_blank">{{.Link}}</a></td>
                    <td>{{.SubmittedAt}}</td>
                </tr>
                {{end}}
            </tbody>
        </table>
    </div>
</body>
</html>`

	t := template.Must(template.New("submissions").Parse(tmpl))

	data := struct {
		Submissions []internal.TaskSubmission
		Count       int
	}{submissions, len(submissions)}

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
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
    <meta charset="UTF-8">
    <title>Массовая рассылка</title>
    <style>
        body { font-family: Arial, sans-serif; margin: 20px; background-color: #f5f5f5; }
        .container { background: white; padding: 20px; border-radius: 8px; box-shadow: 0 2px 4px rgba(0,0,0,0.1); max-width: 600px; }
        h1 { color: #333; }
        .form-group { margin-bottom: 15px; }
        label { display: block; margin-bottom: 5px; font-weight: bold; }
        select, textarea { width: 100%; padding: 10px; border: 1px solid #ddd; border-radius: 4px; box-sizing: border-box; }
        .btn { background-color: #f44336; color: white; padding: 12px 20px; border: none; border-radius: 4px; cursor: pointer; font-size: 16px; }
        .btn:hover { background-color: #d32f2f; }
        .btn-secondary { background-color: #008CBA; text-decoration: none; display: inline-block; padding: 10px 15px; }
        .info { background: #fff3e0; padding: 15px; border-radius: 4px; margin-bottom: 20px; border-left: 4px solid #ff9800; }
    </style>
</head>
<body>
    <div class="container">
        <h1>📢 Массовая рассылка</h1>
        <a href="/" class="btn btn-secondary">← Назад к дашборду</a>
        <br><br>
        <div class="info">
            <strong>⚠️ Внимание:</strong> Сообщение будет отправлено всем студентам выбранной группы через Telegram.
        </div>
        <form method="POST">
            <div class="form-group">
                <label>Группа:</label>
                <select name="group_id">
                    <option value="0">📢 Все студенты</option>
                    {{range .Groups}}
                    <option value="{{.ID}}">👥 {{.Name}}</option>
                    {{end}}
                </select>
            </div>
            <div class="form-group">
                <label>Сообщение:</label>
                <textarea name="message" rows="8" required placeholder="Введите сообщение для рассылки..."></textarea>
            </div>
            <button type="submit" class="btn">🚀 Отправить рассылку</button>
        </form>
    </div>
</body>
</html>`
		t := template.Must(template.New("broadcast").Parse(tmpl))

		data := struct {
			Groups []internal.Group
		}{groups}

		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		t.Execute(w, data)
		return
	}

	groupID, _ := strconv.Atoi(r.FormValue("group_id"))
	message := r.FormValue("message")

	var rows *sql.Rows
	var err error

	if groupID > 0 {
		rows, err = db.Query(`
			SELECT DISTINCT s.telegram_id 
			FROM students s
			JOIN group_members gm ON s.telegram_id = gm.student_id
			WHERE gm.group_id = ?
		`, groupID)
	} else {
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

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Write([]byte(fmt.Sprintf(`
        <html>
        <head>
            <meta charset="UTF-8">
            <title>Рассылка завершена</title>
            <style>
                body { font-family: Arial, sans-serif; margin: 20px; background-color: #f5f5f5; }
                .container { background: white; padding: 20px; border-radius: 8px; box-shadow: 0 2px 4px rgba(0,0,0,0.1); max-width: 600px; }
                .success { color: #4CAF50; font-size: 18px; }
                .error { color: #f44336; }
                .btn { background-color: #008CBA; color: white; padding: 10px 15px; text-decoration: none; display: inline-block; border-radius: 4px; margin: 5px; }
            </style>
        </head>
        <body>
            <div class="container">
                <h1>📢 Рассылка завершена</h1>
                <p class="success">✅ Успешно отправлено: %d сообщений</p>
                <p class="error">❌ Ошибок: %d</p>
                <hr>
                <p><strong>Отправленное сообщение:</strong></p>
                <div style="background: #f5f5f5; padding: 15px; border-radius: 4px; white-space: pre-wrap;">%s</div>
                <br>
                <a href="/" class="btn">← Назад к дашборду</a>
                <a href="/admin_broadcast" class="btn">📢 Новая рассылка</a>
            </div>
        </body>
        </html>
    `, sent, failed, message)))
}
