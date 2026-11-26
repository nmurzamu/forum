package main

import (
	"database/sql"
	"fmt"
	"html/template"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/gofrs/uuid"
	_ "github.com/mattn/go-sqlite3"
	"golang.org/x/crypto/bcrypt"
)

// --- СТРУКТУРЫ ДАННЫХ ---

type UserData struct {
	ID       string
	Username string
	RegDate  string
	Avatar   string
}

type Forum struct {
    ID          string
    Title       string
    Description string
    CreatedBy   string
    TopicCount  int
}

type Topic struct {
	ID         string
	ForumID    string
	Title      string
	AuthorName string
	CreatedAt  string
}

type Post struct {
	ID         string
	AuthorName string
	Content    string
	CreatedAt  string
	Rating     int
}

var db *sql.DB

func main() {
	var err error
	// Открываем базу данных SQLite
	db, err = sql.Open("sqlite3", "./forum.db")
	if err != nil {
		log.Fatal(err)
	}
	defer db.Close()

	// Создаем таблицы, если их нет
	initDB()

	// Раздача статических файлов (CSS, Картинки, Аватарки)
	fs := http.FileServer(http.Dir("static"))
	http.Handle("/static/", http.StripPrefix("/static/", fs))

	// --- МАРШРУТЫ (ROUTES) ---
	
	// Главные страницы
	http.HandleFunc("/", indexHandler)
	http.HandleFunc("/login", loginHandler)
	http.HandleFunc("/register", registerHandler)
	http.HandleFunc("/logout", logoutHandler)
	http.HandleFunc("/profile", profileHandler)
	
	// Форумы и темы
	http.HandleFunc("/forum", forumHandler)
	http.HandleFunc("/topic", topicHandler)
	http.HandleFunc("/create_forum", createForumViewHandler)
	http.HandleFunc("/create_topic", createTopicViewHandler)

	// Действия (POST запросы)
	http.HandleFunc("/save_forum", saveForumHandler)
	http.HandleFunc("/save_topic", saveTopicHandler)
	http.HandleFunc("/save_post", savePostHandler)
	http.HandleFunc("/vote", voteHandler)
	http.HandleFunc("/upload_avatar", uploadAvatarHandler)

	// Запуск сервера
	port := "6767"
	fmt.Printf("\n🚀 Сервер іске қосылды! \n🌍 Адрес: http://localhost:%s\n\n", port)
	log.Fatal(http.ListenAndServe(":"+port, nil))
}

// --- ИНИЦИАЛИЗАЦИЯ БАЗЫ ДАННЫХ ---

func initDB() {
	schema := `
	CREATE TABLE IF NOT EXISTS Users (Id TEXT PRIMARY KEY, Username TEXT UNIQUE, PasswordHash TEXT, AvatarUrl TEXT, CreatedAt DATETIME DEFAULT CURRENT_TIMESTAMP);
	CREATE TABLE IF NOT EXISTS Categories (Id TEXT PRIMARY KEY, Name TEXT);
	CREATE TABLE IF NOT EXISTS Forums (Id TEXT PRIMARY KEY, Title TEXT, Description TEXT, CategoryId TEXT, Created_By TEXT);
	CREATE TABLE IF NOT EXISTS Topics (Id TEXT PRIMARY KEY, ForumId TEXT, AuthorId TEXT, Title TEXT, CreatedAt DATETIME DEFAULT CURRENT_TIMESTAMP);
	CREATE TABLE IF NOT EXISTS Posts (Id TEXT PRIMARY KEY, TopicId TEXT, AuthorId TEXT, Content TEXT, CreatedAt DATETIME DEFAULT CURRENT_TIMESTAMP);
	CREATE TABLE IF NOT EXISTS Votes (PostId TEXT, UserId TEXT, Value INTEGER, PRIMARY KEY(PostId, UserId));`
	db.Exec(schema)

	// Добавляем стандартные категории, если их нет
	var count int
	db.QueryRow("SELECT COUNT(*) FROM Categories").Scan(&count)
	if count == 0 {
		db.Exec("INSERT INTO Categories (Id, Name) VALUES ('1', 'Оқу'), ('2', 'Спорт'), ('3', 'IT'), ('4', 'Көңіл көтеру')")
	}
}

// --- ОБРАБОТЧИКИ СТРАНИЦ ---

func indexHandler(w http.ResponseWriter, r *http.Request) {
    username, _ := getSessionUser(r)
    
    // Запрос к базе. Проверь, что колонки называются именно так!
    rows, err := db.Query("SELECT Id, Title, Description FROM Forums")
    if err != nil {
        log.Println("Ошибка запроса к БД:", err)
    }
    defer rows.Close()

    var forums []Forum
    for rows.Next() {
        var f Forum
        // Сканируем данные из БД в структуру
        err := rows.Scan(&f.ID, &f.Title, &f.Description)
        if err != nil {
            log.Println("Ошибка сканирования ряда:", err)
            continue
        }
        
        // Считаем количество тем для каждого форума
        db.QueryRow("SELECT COUNT(*) FROM Topics WHERE ForumId = ?", f.ID).Scan(&f.TopicCount)
        
        forums = append(forums, f)
    }

    // Передаем данные в шаблон
    data := map[string]interface{}{
        "Username": username,
        "Forums":   forums,
    }
    
    render(w, "index.html", data)
}
func forumHandler(w http.ResponseWriter, r *http.Request) {
    // Получаем ID форума из ссылки /forum?id=...
	username, _ := getSessionUser(r)
    forumID := r.URL.Query().Get("id")
    if forumID == "" {
        http.Redirect(w, r, "/", 303)
        return
    }

    // 1. Получаем инфу о самом форуме
    var f Forum
    err := db.QueryRow("SELECT Id, Title, Description FROM Forums WHERE Id = ?", forumID).Scan(&f.ID, &f.Title, &f.Description)
    if err != nil {
        log.Printf("Ошибка: Форум %s не найден", forumID)
        http.Redirect(w, r, "/", 303)
        return
    }

    // 2. Получаем темы этого форума
    rows, err := db.Query(`
        SELECT t.Id, t.Title, u.Username, t.CreatedAt 
        FROM Topics t 
        JOIN Users u ON t.AuthorId = u.Id 
        WHERE t.ForumId = ? 
        ORDER BY t.CreatedAt DESC`, forumID)
    
    if err != nil {
        log.Println("Ошибка запроса тем:", err)
    }
    defer rows.Close()

    var topics []Topic
    for rows.Next() {
        var t Topic
        // ВАЖНО: Проверь порядок колонок!
        err := rows.Scan(&t.ID, &t.Title, &t.AuthorName, &t.CreatedAt)
        if err != nil {
            log.Println("Ошибка Scan темы:", err)
            continue
        }
        topics = append(topics, t)
    }

    // 3. Рендерим страницу
    render(w, "forum.html", map[string]interface{}{
		"Username": username,
		"IsLoggedIn": username != "",
        "Forum":  f,
        "Topics": topics,
    })
}

func topicHandler(w http.ResponseWriter, r *http.Request) {
	topicID := r.URL.Query().Get("id")
	var t Topic
	err := db.QueryRow(`
		SELECT t.Id, t.Title, u.Username, t.CreatedAt, t.ForumId 
		FROM Topics t 
		JOIN Users u ON t.AuthorId = u.Id 
		WHERE t.Id = ?`, topicID).Scan(&t.ID, &t.Title, &t.AuthorName, &t.CreatedAt, &t.ForumID)

	if err != nil {
		http.Error(w, "Тема не найдена", 404)
		return
	}

	rows, _ := db.Query(`
		SELECT p.Id, u.Username, p.Content, p.CreatedAt,
		(SELECT TOTAL(Value) FROM Votes WHERE PostId = p.Id) as Rating
		FROM Posts p 
		JOIN Users u ON p.AuthorId = u.Id 
		WHERE p.TopicId = ? ORDER BY p.CreatedAt ASC`, topicID)
	defer rows.Close()

	var posts []Post
	for rows.Next() {
		var p Post
		var rating float64
		rows.Scan(&p.ID, &p.AuthorName, &p.Content, &p.CreatedAt, &rating)
		p.Rating = int(rating)
		posts = append(posts, p)
	}

	username, _ := getSessionUser(r)
	render(w, "topic.html", map[string]interface{}{
		"Topic":      t,
		"Posts":      posts,
		"IsLoggedIn": username != "",
	})
}

// --- АВТОРИЗАЦИЯ И ПРОФИЛЬ ---

func registerHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method == "GET" {
		render(w, "register.html", nil)
		return
	}
	user := r.FormValue("username")
	pass := r.FormValue("password")
	
	id, _ := uuid.NewV4()
	hash, _ := bcrypt.GenerateFromPassword([]byte(pass), bcrypt.DefaultCost)

	_, err := db.Exec("INSERT INTO Users (Id, Username, PasswordHash) VALUES (?, ?, ?)", 
		id.String(), user, string(hash))
	
	if err != nil {
		render(w, "register.html", map[string]string{"Error": "Бұл есім бос емес"})
		return
	}
	http.Redirect(w, r, "/login", 303)
}

func loginHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method == "GET" {
		render(w, "login.html", nil)
		return
	}
	user := r.FormValue("username")
	pass := r.FormValue("password")

	var dbID, dbHash string
	err := db.QueryRow("SELECT Id, PasswordHash FROM Users WHERE Username = ?", user).Scan(&dbID, &dbHash)
	
	if err != nil || bcrypt.CompareHashAndPassword([]byte(dbHash), []byte(pass)) != nil {
		render(w, "login.html", map[string]string{"Error": "Қате логин немесе пароль"})
		return
	}

	http.SetCookie(w, &http.Cookie{
		Name:  "session",
		Value: user + ":" + dbID,
		Path:  "/",
	})
	http.Redirect(w, r, "/", 303)
}

func profileHandler(w http.ResponseWriter, r *http.Request) {
	_, userID := getSessionUser(r)
	if userID == "" {
		http.Redirect(w, r, "/login", 303)
		return
	}
	var u UserData
	u.ID = userID
	db.QueryRow("SELECT Username, CreatedAt, AvatarUrl FROM Users WHERE Id = ?", userID).Scan(&u.Username, &u.RegDate, &u.Avatar)

	render(w, "user.html", u)
}

func uploadAvatarHandler(w http.ResponseWriter, r *http.Request) {
	_, userID := getSessionUser(r)
	if userID == "" { return }

	file, header, err := r.FormFile("avatar")
	if err != nil { return }
	defer file.Close()

	ext := filepath.Ext(header.Filename)
	newFileName := userID + ext
	dst, _ := os.Create("./static/avatars/" + newFileName)
	defer dst.Close()
	io.Copy(dst, file)

	db.Exec("UPDATE Users SET AvatarUrl = ? WHERE Id = ?", newFileName, userID)
	http.Redirect(w, r, "/profile", 303)
}

func logoutHandler(w http.ResponseWriter, r *http.Request) {
	http.SetCookie(w, &http.Cookie{Name: "session", Value: "", MaxAge: -1, Path: "/"})
	http.Redirect(w, r, "/", 303)
}

// --- СОХРАНЕНИЕ ДАННЫХ (POST) ---

func saveForumHandler(w http.ResponseWriter, r *http.Request) {
    username, userID := getSessionUser(r) // Получаем данные автора
    if userID == "" {
        http.Redirect(w, r, "/login", 303)
        return
    }

    id, _ := uuid.NewV4()
    title := r.FormValue("title")
    desc := r.FormValue("description")

    // ВАЖНО: Количество знаков ? должно совпадать с количеством полей
    query := "INSERT INTO Forums (Id, Title, Description, Created_By) VALUES (?, ?, ?, ?)"
    _, err := db.Exec(query, id.String(), title, desc, username) // Сохраняем имя автора в Created_By
    
    if err != nil {
        log.Printf("ОШИБКА БД: %v", err) // Это высветится в терминале Ubuntu
        return
    }

    http.Redirect(w, r, "/", 303)
}

func saveTopicHandler(w http.ResponseWriter, r *http.Request) {
    _, userID := getSessionUser(r)
    if userID == "" { return }

    // Проверь, как передается forum_id. 
    // Если в ссылке <form action="/save_topic?forum_id=...">, то:
    forumID := r.URL.Query().Get("forum_id")
    
    // Если forumID пустой, попробуй вытащить из скрытого поля формы:
    if forumID == "" {
        forumID = r.FormValue("forum_id")
    }

    log.Printf("DEBUG: Сохраняем тему для форума ID: [%s]", forumID) // Проверь это в терминале!

    topicID, _ := uuid.NewV4()
    title := r.FormValue("title")
    content := r.FormValue("content")

    // Сохраняем (убедись, что forumID тут не пустой!)
    _, err := db.Exec("INSERT INTO Topics (Id, ForumId, AuthorId, Title) VALUES (?, ?, ?, ?)", 
        topicID.String(), forumID, userID, title)
    
    if err != nil {
        log.Println("Ошибка сохранения темы:", err)
        return
    }

    // Сохраняем первый пост темы
    postID, _ := uuid.NewV4()
    db.Exec("INSERT INTO Posts (Id, TopicId, AuthorId, Content) VALUES (?, ?, ?, ?)", 
        postID.String(), topicID.String(), userID, content)

    http.Redirect(w, r, "/topic?id="+topicID.String(), 303)
}

func savePostHandler(w http.ResponseWriter, r *http.Request) {
    _, userID := getSessionUser(r)
    if userID == "" { 
        log.Println("SavePost: Пользователь не авторизован")
        http.Redirect(w, r, "/login", 303)
        return 
    }

    topicID := r.FormValue("topic_id")
    content := r.FormValue("content")

    // Логируем для проверки в терминале Ubuntu
    log.Printf("Попытка сохранить пост: TopicID=%s, UserID=%s", topicID, userID)

    postID, _ := uuid.NewV4()
    
    _, err := db.Exec("INSERT INTO Posts (Id, TopicId, AuthorId, Content) VALUES (?, ?, ?, ?)", 
        postID.String(), topicID, userID, content)
    
    if err != nil {
        log.Printf("ОШИБКА SQL: %v", err) // Если в базе нет таблицы или колонки — ты это увидишь здесь
        http.Error(w, "Ошибка сохранения", 500)
        return
    }
    
    http.Redirect(w, r, "/topic?id="+topicID, 303)
}

func voteHandler(w http.ResponseWriter, r *http.Request) {
	_, userID := getSessionUser(r)
	if userID == "" { return }

	postID := r.URL.Query().Get("post_id")
	val := r.URL.Query().Get("val")

	db.Exec("INSERT OR REPLACE INTO Votes (PostId, UserId, Value) VALUES (?, ?, ?)", 
		postID, userID, val)
	
	http.Redirect(w, r, r.Referer(), 303)
}

func createForumViewHandler(w http.ResponseWriter, r *http.Request) {
    _, userID := getSessionUser(r)
    if userID == "" {
        http.Redirect(w, r, "/login", 303)
        return
    }

    // Загружаем категории
    rows, _ := db.Query("SELECT Id, Name FROM Categories")
    defer rows.Close()

    type Category struct {
        Id   string
        Name string
    }
    var cats []Category
    for rows.Next() {
        var c Category
        rows.Scan(&c.Id, &c.Name)
        cats = append(cats, c)
    }

    render(w, "create_forum.html", map[string]interface{}{
        "Categories": cats,
    })
}

func createTopicViewHandler(w http.ResponseWriter, r *http.Request) {
    // Получаем ID форума из ссылки
    fID := r.URL.Query().Get("forum_id")
    
    // ПРОВЕРКА В ТЕРМИНАЛЕ
    log.Printf("Переход на страницу создания темы для форума: %s", fID)

    if fID == "" {
        log.Println("ОШИБКА: forum_id пустой!")
        http.Redirect(w, r, "/", 303) // Вот почему может кидать на главную
        return
    }

    render(w, "create_topic.html", map[string]string{
        "ForumId": fID,
    })
}


func getSessionUser(r *http.Request) (string, string) {
	c, err := r.Cookie("session")
	if err != nil { return "", "" }
	parts := strings.Split(c.Value, ":")
	if len(parts) != 2 { return "", "" }
	return parts[0], parts[1]
}

func render(w http.ResponseWriter, tmpl string, data interface{}) {
	t, err := template.ParseFiles(tmpl)
	if err != nil {
		http.Error(w, "Ошибка шаблона: "+err.Error(), 500)
		return
	}
	t.Execute(w, data)
}