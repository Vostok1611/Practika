package main

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"text/template"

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
	CreatedAt  string
}

var db *sql.DB

func main() {
	var err error
	db, err = sql.Open("sqlite", "./practice.db")
	if err != nil {
		log.Fatal(err)
	}
	defer db.Close()

	http.HandleFunc("/", dashboardHandler)
	http.HandleFunc("/export", exportHandler)
	http.HandleFunc("/groups", groupsHandler)
	http.HandleFunc("/feedback", feedbackHandler)
	http.HandleFunc("/basin", basinHandler)

	log.Println("Веб-дашборд запущен на http://localhost:8080")
	log.Fatal(http.ListenAndServe(":8080", nil))
}

func dashboardHandler(w http.ResponseWriter, r *http.Request) {
	rows, err := db.Query("SELECT id, telegram_id, encrypted_data, status, created_at FROM students ORDER BY created_at DESC")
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

		err := rows.Scan(&id, &telegramID, &encryptedData, &status, &createdAt)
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
			CreatedAt:  createdAt,
		})
	}

	tmpl := `<!DOCTYPE html>
<html>
<head>
    <title>Дашборд практики</title>
    <style>
        body { font-family: Arial; margin: 20px; }
        table { border-collapse: collapse; width: 100%; }
        th, td { border: 1px solid #ddd; padding: 8px; text-align: left; }
        th { background-color: #4CAF50; color: white; }
        tr:nth-child(even) { background-color: #f2f2f2; }
        .btn { background-color: #008CBA; color: white; padding: 10px; margin: 5px; text-decoration: none; display: inline-block; }
    </style>
</head>
<body>
    <h1>Дашборд практики</h1>
    <p>Всего заявок: {{.Count}}</p>
    <a href="/export" class="btn">Выгрузить Excel</a>
    <a href="/groups" class="btn">Просмотр групп</a>
    <a href="/feedback" class="btn">Обратная связь</a>
    <a href="/basin" class="btn">Участники бассейна</a>
    <br><br>
    <table>
        <thead>
            <tr><th>ID</th><th>Telegram ID</th><th>ФИО</th><th>Вуз и курс</th><th>Направление</th><th>Статус</th><th>Дата</th></tr>
        </thead>
        <tbody>
            {{range .Students}}
            <tr>
                <td>{{.ID}}</td>
                <td>{{.TelegramID}}</td>
                <td>{{.FullName}}</td>
                <td>{{.University}}</td>
                <td>{{.Direction}}</td>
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
	rows, err := db.Query("SELECT id, telegram_id, encrypted_data, status, created_at FROM students ORDER BY created_at DESC")
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	defer rows.Close()

	f := excelize.NewFile()
	sheet := "Sheet1"

	headers := []string{"ID", "Telegram ID", "ФИО", "Вуз и курс", "Курс", "Направление", "Статус", "Бассейн", "Дата подачи"}
	for i, h := range headers {
		cell, _ := excelize.CoordinatesToCellName(i+1, 1)
		f.SetCellValue(sheet, cell, h)
	}

	row := 2
	for rows.Next() {
		var id int
		var telegramID int64
		var encryptedData, status, createdAt string

		rows.Scan(&id, &telegramID, &encryptedData, &status, &createdAt)

		decrypted, _ := internal.Decrypt(encryptedData)
		var data internal.StudentData
		json.Unmarshal([]byte(decrypted), &data)

		// Проверяем участие в бассейне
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
		f.SetCellValue(sheet, fmt.Sprintf("G%d", row), status)
		f.SetCellValue(sheet, fmt.Sprintf("H%d", row), basinFlag)
		f.SetCellValue(sheet, fmt.Sprintf("I%d", row), createdAt)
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
    <a href="/" class="btn">Назад к дашборду</a>
    <br><br>
    <table>
        <thead>
            <tr><th>ID</th><th>Название</th><th>Ссылка на кейс</th></tr>
        </thead>
        <tbody>
            {{range .}}
            <tr>
                <td>{{.ID}}</td>
                <td>{{.Name}}</td>
                <td><a href="{{.CaseLink}}">{{.CaseLink}}</a></td>
            </tr>
            {{end}}
        </tbody>
    </table>
</body>
</html>`

	t := template.Must(template.New("groups").Parse(tmpl))
	w.Header().Set("Content-Type", "text/html")
	t.Execute(w, groups)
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
            <li>5 звезд: {{index .Stats.rating_counts 5}}</li>
            <li>4 звезды: {{index .Stats.rating_counts 4}}</li>
            <li>3 звезды: {{index .Stats.rating_counts 3}}</li>
            <li>2 звезды: {{index .Stats.rating_counts 2}}</li>
            <li>1 звезда: {{index .Stats.rating_counts 1}}</li>
        </ul>
    </div>
    
    <h3>Все отзывы</h3>
    <table>
        <thead>
            <tr><th>ID</th><th>Группа</th><th>Оценка</th><th>Комментарий</th><th>Дата</th></tr>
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
            <tr><th>ID</th><th>ФИО</th><th>Даты практики</th><th>Дата записи</th></tr>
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
