package middleware

import (
	"fmt"
	"net/http"
	"sync"

	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/setting/operation_setting"

	"github.com/gin-gonic/gin"
)

type concurrencyCounter struct {
	mu      sync.Mutex
	current int32
	retired bool
}

// concurrencyCounters is process-local. A deployment-wide limit requires a
// separate Redis semaphore design; this middleware does not coordinate nodes.
var concurrencyCounters sync.Map

func acquireConcurrency(userID int, limit int) (*concurrencyCounter, bool) {
	for {
		value, _ := concurrencyCounters.LoadOrStore(userID, &concurrencyCounter{})
		counter := value.(*concurrencyCounter)
		counter.mu.Lock()
		if counter.retired {
			counter.mu.Unlock()
			continue
		}
		if counter.current >= int32(limit) {
			counter.mu.Unlock()
			return nil, false
		}
		counter.current++
		counter.mu.Unlock()
		return counter, true
	}
}

func releaseConcurrency(userID int, counter *concurrencyCounter) {
	counter.mu.Lock()
	if counter.current <= 0 {
		counter.mu.Unlock()
		return
	}
	counter.current--
	if counter.current == 0 {
		counter.retired = true
		concurrencyCounters.CompareAndDelete(userID, counter)
	}
	counter.mu.Unlock()
}

// ConcurrencyLimit 用户并发限制中间件。必须挂载在 TokenAuth() 之后（需要 userId）。
func ConcurrencyLimit() gin.HandlerFunc {
	return func(c *gin.Context) {
		setting := operation_setting.GetConcurrencySetting()
		if !setting.Enabled {
			c.Next()
			return
		}

		userID := c.GetInt("id")
		if userID == 0 || model.IsAdmin(userID) {
			c.Next()
			return
		}

		maxConcurrent := resolveMaxConcurrent(userID)
		counter, acquired := acquireConcurrency(userID, maxConcurrent)
		if !acquired {
			abortWithOpenAiMessage(c, http.StatusTooManyRequests,
				fmt.Sprintf("并发请求数已达上限（%d），请等待当前请求完成后重试", maxConcurrent))
			return
		}
		defer releaseConcurrency(userID, counter)
		c.Next()
	}
}

func resolveMaxConcurrent(userID int) int {
	setting := operation_setting.GetConcurrencySetting()
	userCache, err := model.GetUserCache(userID)
	if err != nil {
		return setting.FreeDefault
	}
	if userCache.IsPaid {
		if userCache.MaxConcurrent > setting.PaidDefault {
			return userCache.MaxConcurrent
		}
		return setting.PaidDefault
	}
	if userCache.MaxConcurrent >= 1 {
		return userCache.MaxConcurrent
	}
	return setting.FreeDefault
}

func GetUserCurrentConcurrency(userID int) int32 {
	for {
		value, ok := concurrencyCounters.Load(userID)
		if !ok {
			return 0
		}
		counter := value.(*concurrencyCounter)
		counter.mu.Lock()
		if counter.retired {
			counter.mu.Unlock()
			continue
		}
		current := counter.current
		counter.mu.Unlock()
		return current
	}
}

func ResolveEffectiveConcurrency(userID int) int {
	return resolveMaxConcurrent(userID)
}
