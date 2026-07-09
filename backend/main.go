package main

import (
	"log"
	"net/http"
	"os"
	"strconv"
	"time"

	"github.com/gin-contrib/cors"
	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
)

type Player struct {
	ID         uint      `gorm:"primaryKey" json:"id"`
	Name       string    `json:"name"`
	TimeSlot   string    `json:"timeSlot"`
	Date       string    `json:"date"` // Format: YYYY-MM-DD
	JoinedAt   time.Time `json:"joinedAt"`
	IsGuest    bool      `json:"isGuest" gorm:"default:false"`
	GuestBy    string    `json:"guestBy"`
	Paid       bool      `json:"paid" gorm:"default:false"`
	PictureURL string    `json:"pictureUrl"`
	GroupID    string    `json:"groupId" gorm:"default:'default_group'"`
}

type BotSetting struct {
	GroupID                     string `gorm:"primaryKey" json:"groupId"`
	DailyPollEnabled            bool   `json:"dailyPollEnabled" gorm:"default:true"`
	DailyPollTimeEnabled        bool   `json:"dailyPollTimeEnabled" gorm:"default:true"`
	DailyPollTime               string `json:"dailyPollTime" gorm:"default:'16:00'"`
	CancellationDeadlineEnabled bool   `json:"cancellationDeadlineEnabled" gorm:"default:true"`
	CancellationDeadline        string `json:"cancellationDeadline" gorm:"default:'17:00'"`
	RulesEnabled                bool   `json:"rulesEnabled" gorm:"default:true"`
	Rules                       string `json:"rules"`
	SkipNextPoll                bool   `json:"skipNextPoll" gorm:"default:false"`
}

type PermanentMember struct {
	ID       uint   `gorm:"primaryKey" json:"id"`
	Name     string `json:"name"`
	TimeSlot string `json:"timeSlot"`
	GroupID  string `json:"groupId"`
}

type GroupAdmin struct {
	ID      uint   `gorm:"primaryKey" json:"id"`
	Name    string `json:"name"` // ชื่อที่ใช้ล็อกอิน (Display Name)
	GroupID string `json:"groupId"`
}

var db *gorm.DB

func main() {
	var err error
	// เชื่อมโยงฐานข้อมูล TiDB Cloud (MySQL compatible)
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		dsn = "38gGiBe99ZNdTMq.root:2DAhpGCNOCwaA8GI@tcp(gateway01.ap-southeast-1.prod.aws.tidbcloud.com:4000)/test?tls=true&charset=utf8mb4&parseTime=True&loc=Local"
	}
	
	db, err = gorm.Open(mysql.Open(dsn), &gorm.Config{})
	if err != nil {
		log.Println("⚠️ failed to connect TiDB Cloud database: ", err)
		log.Println("🔄 Falling back to local SQLite database (badminton.db)...")
		
		db, err = gorm.Open(sqlite.Open("badminton.db"), &gorm.Config{})
		if err != nil {
			log.Fatal("failed to connect local SQLite database: ", err)
		}
	}

	// สร้างตารางโครงสร้างอัตโนมัติรวมถึง GroupAdmin
	db.AutoMigrate(&Player{}, &BotSetting{}, &PermanentMember{}, &GroupAdmin{})

	// เพิ่มรายชื่อ Phuttipong เป็นแอดมินกลุ่มโดยอัตโนมัติ (และ Phuttiphong เพื่อความปลอดภัยจากตัวสะกด)
	var count int64
	db.Model(&GroupAdmin{}).Count(&count)
	if count == 0 {
		db.Create(&GroupAdmin{Name: "Phuttipong", GroupID: "default_group"})
		db.Create(&GroupAdmin{Name: "Phuttiphong", GroupID: "default_group"})
	}

	r := gin.Default()

	r.Use(cors.New(cors.Config{
		AllowOrigins:     []string{"*"},
		AllowMethods:     []string{"GET", "POST", "PUT", "PATCH", "DELETE", "OPTIONS"},
		AllowHeaders:     []string{"Origin", "Content-Type", "Accept", "Authorization"},
		ExposeHeaders:    []string{"Content-Length"},
		AllowCredentials: true,
		MaxAge:           12 * time.Hour,
	}))

	// API endpoints
	r.GET("/api/sessions/today", getTodaySessions)
	r.POST("/api/sessions/join", joinSession)
	r.POST("/api/sessions/cancel", cancelSession)
	r.POST("/api/sessions/reset", resetTodaySessions)
	r.POST("/api/sessions/pay", togglePayment)

	// Settings & Customizations
	r.GET("/api/settings", getSettings)
	r.POST("/api/settings", updateSettings)

	// Permanent Members
	r.GET("/api/members/permanent", getPermanentMembers)
	r.POST("/api/members/permanent", addPermanentMember)
	r.DELETE("/api/members/permanent/:id", deletePermanentMember)

	// Admins Management
	r.GET("/api/admins", getAdmins)
	r.POST("/api/admins", addAdmin)
	r.DELETE("/api/admins/:id", deleteAdmin)

	// Statistics
	r.GET("/api/stats/monthly", getMonthlyStats)
	r.GET("/api/groups", getGroups)

	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}
	log.Println("Server is running on port " + port + "...")
	r.Run(":" + port)
}

func getTodaySessions(c *gin.Context) {
	groupID := c.Query("groupId")
	if groupID == "" {
		groupID = "default_group"
	}
	today := time.Now().Format("2006-01-02")
	var players []Player
	db.Where("date = ? AND group_id = ?", today, groupID).Find(&players)
	c.JSON(http.StatusOK, players)
}

type JoinRequest struct {
	Name       string `json:"name" binding:"required"`
	TimeSlot   string `json:"timeSlot" binding:"required"`
	IsGuest    bool   `json:"isGuest"`
	GuestBy    string `json:"guestBy"`
	PictureURL string `json:"pictureUrl"`
	GroupID    string `json:"groupId"`
}

func joinSession(c *gin.Context) {
	var req JoinRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	if req.GroupID == "" {
		req.GroupID = "default_group"
	}

	today := time.Now().Format("2006-01-02")
	var player Player

	result := db.Where("name = ? AND date = ? AND group_id = ?", req.Name, today, req.GroupID).First(&player)
	
	if result.Error == nil {
		player.TimeSlot = req.TimeSlot
		player.JoinedAt = time.Now()
		player.PictureURL = req.PictureURL
		db.Save(&player)
	} else {
		player = Player{
			Name:       req.Name,
			TimeSlot:   req.TimeSlot,
			Date:       today,
			JoinedAt:   time.Now(),
			IsGuest:    req.IsGuest,
			GuestBy:    req.GuestBy,
			PictureURL: req.PictureURL,
			GroupID:    req.GroupID,
		}
		db.Create(&player)
	}

	c.JSON(http.StatusOK, player)
}

type CancelRequest struct {
	Name    string `json:"name" binding:"required"`
	GroupID string `json:"groupId"`
}

func cancelSession(c *gin.Context) {
	var req CancelRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	if req.GroupID == "" {
		req.GroupID = "default_group"
	}

	today := time.Now().Format("2006-01-02")
	db.Where("name = ? AND date = ? AND group_id = ?", req.Name, today, req.GroupID).Delete(&Player{})

	c.JSON(http.StatusOK, gin.H{"message": "ยกเลิกคิวสำเร็จ"})
}

type PayRequest struct {
	ID   uint `json:"id" binding:"required"`
	Paid bool `json:"paid"`
}

func togglePayment(c *gin.Context) {
	var req PayRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	var player Player
	if err := db.First(&player, req.ID).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "ไม่พบข้อมูลผู้เล่น"})
		return
	}

	player.Paid = req.Paid
	db.Save(&player)
	c.JSON(http.StatusOK, player)
}

func getSettings(c *gin.Context) {
	groupID := c.Query("groupId")
	if groupID == "" {
		groupID = "default_group"
	}

	var settings BotSetting
	result := db.Where("group_id = ?", groupID).First(&settings)
	if result.Error != nil {
		settings = BotSetting{
			GroupID:                     groupID,
			DailyPollEnabled:            true,
			DailyPollTimeEnabled:        true,
			DailyPollTime:               "16:00",
			CancellationDeadlineEnabled: true,
			CancellationDeadline:        "17:00",
			RulesEnabled:                true,
			Rules:                       "1. ตีแบดอย่างสนุกสนาน\n2. แชร์ค่าคอร์ทและค่าลูกเท่าๆ กัน",
			SkipNextPoll:                false,
		}
		db.Create(&settings)
	}

	c.JSON(http.StatusOK, settings)
}

func updateSettings(c *gin.Context) {
	var req BotSetting
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	db.Save(&req)
	c.JSON(http.StatusOK, req)
}

func getPermanentMembers(c *gin.Context) {
	groupID := c.Query("groupId")
	if groupID == "" {
		groupID = "default_group"
	}

	var members []PermanentMember
	db.Where("group_id = ?", groupID).Find(&members)
	c.JSON(http.StatusOK, members)
}

func addPermanentMember(c *gin.Context) {
	var req PermanentMember
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	if req.GroupID == "" {
		req.GroupID = "default_group"
	}

	db.Create(&req)
	c.JSON(http.StatusOK, req)
}

func deletePermanentMember(c *gin.Context) {
	idStr := c.Param("id")
	id, err := strconv.Atoi(idStr)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "รหัส ID ไม่ถูกต้อง"})
		return
	}

	db.Delete(&PermanentMember{}, id)
	c.JSON(http.StatusOK, gin.H{"message": "ลบสมาชิกขาประจำสำเร็จ"})
}

// Admins Handlers
func getAdmins(c *gin.Context) {
	groupID := c.Query("groupId")
	if groupID == "" {
		groupID = "default_group"
	}
	var admins []GroupAdmin
	db.Where("group_id = ?", groupID).Find(&admins)
	c.JSON(http.StatusOK, admins)
}

func addAdmin(c *gin.Context) {
	var req GroupAdmin
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if req.GroupID == "" {
		req.GroupID = "default_group"
	}
	db.Create(&req)
	c.JSON(http.StatusOK, req)
}

func deleteAdmin(c *gin.Context) {
	idStr := c.Param("id")
	id, err := strconv.Atoi(idStr)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "รหัส ID ไม่ถูกต้อง"})
		return
	}
	db.Delete(&GroupAdmin{}, id)
	c.JSON(http.StatusOK, gin.H{"message": "ลบแอดมินสำเร็จ"})
}

func getMonthlyStats(c *gin.Context) {
	groupID := c.Query("groupId")
	if groupID == "" {
		groupID = "default_group"
	}

	now := time.Now()
	currentMonth := now.Format("2006-01") // YYYY-MM

	var totalSessions int64
	db.Model(&Player{}).Where("date LIKE ? AND group_id = ?", currentMonth+"-%", groupID).Distinct("date").Count(&totalSessions)

	var totalPlayers int64
	db.Model(&Player{}).Where("date LIKE ? AND group_id = ?", currentMonth+"-%", groupID).Count(&totalPlayers)

	type TopPlayer struct {
		Name  string `json:"name"`
		Count int    `json:"count"`
	}
	var topPlayers []TopPlayer
	db.Model(&Player{}).
		Select("name, count(*) as count").
		Where("date LIKE ? AND group_id = ?", currentMonth+"-%", groupID).
		Group("name").
		Order("count DESC").
		Limit(5).
		Scan(&topPlayers)

	type PopularSlot struct {
		TimeSlot string `json:"timeSlot"`
		Count    int    `json:"count"`
	}
	var popularSlots []PopularSlot
	db.Model(&Player{}).
		Select("time_slot, count(*) as count").
		Where("date LIKE ? AND group_id = ?", currentMonth+"-%", groupID).
		Group("time_slot").
		Order("count DESC").
		Scan(&popularSlots)

	c.JSON(http.StatusOK, gin.H{
		"totalSessions": totalSessions,
		"totalPlayers":  totalPlayers,
		"topPlayers":    topPlayers,
		"popularSlots":  popularSlots,
	})
}

func resetTodaySessions(c *gin.Context) {
	groupID := c.Query("groupId")
	if groupID == "" {
		groupID = "default_group"
	}
	today := time.Now().Format("2006-01-02")
	db.Where("date = ? AND group_id = ?", today, groupID).Delete(&Player{})
	c.JSON(http.StatusOK, gin.H{"message": "รีเซ็ตคิวสำเร็จ"})
}

func getGroups(c *gin.Context) {
	var groupIDs []string
	db.Model(&BotSetting{}).Pluck("group_id", &groupIDs)
	c.JSON(http.StatusOK, groupIDs)
}
