package model

import "time"

// AlertHistory 告警历史记录
type AlertHistory struct {
	Id        int       `json:"id"`
	Type      string    `json:"type" gorm:"type:varchar(50);index"`
	Title     string    `json:"title" gorm:"type:varchar(255)"`
	Content   string    `json:"content" gorm:"type:text"`
	Status    string    `json:"status" gorm:"type:varchar(20);default:'sent'"`
	ErrorMsg  string    `json:"error_msg" gorm:"type:text"` // 发送失败时的错误信息
	CreatedAt time.Time `json:"created_at" gorm:"index"`
}

func (AlertHistory) TableName() string {
	return "alert_histories"
}
