#!/bin/bash
# ============================================================
# NewAPI 数据库自动备份脚本
# 部署：复制到服务器后 chmod +x db_backup.sh
# 定时：0 3 * * * /opt/new-api/db_backup.sh
# ============================================================

# === 配置 ===
MYSQL_USER="root"
MYSQL_PASS="mysql_onlywjt"
DB_NAME="oneapi"
BACKUP_DIR="/backup/mysql"
KEEP_DAYS=7                    # 保留天数
LOG_FILE="/var/log/db_backup.log"

# === 通知配置（可选，留空则不通知）===
SC_KEY=""

# ============================================================
# 不要修改以下内容
# ============================================================

DATE=$(date '+%Y%m%d_%H%M%S')
BACKUP_FILE="${BACKUP_DIR}/${DB_NAME}_${DATE}.sql.gz"

log() {
    echo "[$(date '+%Y-%m-%d %H:%M:%S')] $1" | tee -a "$LOG_FILE"
}

notify() {
    if [ -n "$SC_KEY" ]; then
        curl -s -o /dev/null "https://sctapi.ftqq.com/${SC_KEY}.send" \
            --data-urlencode "title=$1" --data-urlencode "desp=$2" 2>/dev/null
    fi
}

# 创建备份目录
mkdir -p "$BACKUP_DIR"

log "========== 开始备份 =========="

# 执行备份
mysqldump -u${MYSQL_USER} -p${MYSQL_PASS} \
    --single-transaction \
    --routines \
    --events \
    --triggers \
    --hex-blob \
    --default-character-set=utf8mb4 \
    ${DB_NAME} 2>/tmp/db_backup_err.log | gzip > "$BACKUP_FILE"

DUMP_RC=${PIPESTATUS[0]}

if [ $DUMP_RC -ne 0 ] || [ ! -s "$BACKUP_FILE" ]; then
    ERR=$(tail -3 /tmp/db_backup_err.log 2>/dev/null)
    log "❌ 备份失败: ${ERR}"
    notify "❌ 数据库备份失败" "时间: $(date '+%Y-%m-%d %H:%M:%S')
错误: ${ERR}"
    rm -f "$BACKUP_FILE" /tmp/db_backup_err.log
    exit 1
fi

rm -f /tmp/db_backup_err.log

# 获取备份大小
BACKUP_SIZE=$(du -h "$BACKUP_FILE" | awk '{print $1}')

# 获取记录数
RECORD_COUNT=$(mysql -u${MYSQL_USER} -p${MYSQL_PASS} -N -s -e \
    "SELECT COUNT(*) FROM ${DB_NAME}.logs;" 2>/dev/null)
TABLE_COUNT=$(mysql -u${MYSQL_USER} -p${MYSQL_PASS} -N -s -e \
    "SELECT COUNT(*) FROM information_schema.tables WHERE table_schema='${DB_NAME}';" 2>/dev/null)

log "✅ 备份成功: ${BACKUP_FILE} (${BACKUP_SIZE})"
log "   表数: ${TABLE_COUNT}, 日志条数: ${RECORD_COUNT}"

# 清理过期备份
DELETED=$(find "$BACKUP_DIR" -name "${DB_NAME}_*.sql.gz" -mtime +${KEEP_DAYS} -delete -print | wc -l)
if [ "$DELETED" -gt 0 ]; then
    log "🗑️ 清理过期备份: ${DELETED} 个文件"
fi

# 列出当前备份
TOTAL_SIZE=$(du -sh "$BACKUP_DIR" 2>/dev/null | awk '{print $1}')
TOTAL_FILES=$(find "$BACKUP_DIR" -name "${DB_NAME}_*.sql.gz" | wc -l)
log "   当前备份: ${TOTAL_FILES} 个文件, 总计 ${TOTAL_SIZE}"

log "========== 备份完成 =========="

notify "✅ 数据库备份成功" "文件: ${BACKUP_FILE}
大小: ${BACKUP_SIZE}
表数: ${TABLE_COUNT}
日志: ${RECORD_COUNT} 条
保留: ${TOTAL_FILES} 个备份 (${TOTAL_SIZE})
时间: $(date '+%Y-%m-%d %H:%M:%S')"
