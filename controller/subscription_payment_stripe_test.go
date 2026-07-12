package controller

import (
	"bytes"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/setting"
	"github.com/QuantumNous/new-api/setting/operation_setting"
	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func setupStripeSubscriptionControllerTest(t *testing.T) (*gorm.DB, *model.User, *model.SubscriptionPlan) {
	t.Helper()
	gin.SetMode(gin.TestMode)
	common.SetDatabaseTypes(common.DatabaseTypeSQLite, common.DatabaseTypeSQLite)
	common.RedisEnabled = false

	db, err := gorm.Open(sqlite.Open(fmt.Sprintf("file:%s?mode=memory&cache=shared", t.Name())), &gorm.Config{})
	require.NoError(t, err)
	model.DB = db
	model.LOG_DB = db
	require.NoError(t, db.AutoMigrate(&model.User{}, &model.SubscriptionPlan{}, &model.SubscriptionOrder{}, &model.UserSubscription{}, &model.TopUp{}))

	user := &model.User{Username: "stripe-sub-user", Email: "stripe@example.com", Status: common.UserStatusEnabled}
	require.NoError(t, db.Create(user).Error)
	plan := &model.SubscriptionPlan{Title: "Stripe plan", PriceAmount: 9.99, Enabled: true, StripePriceId: "price_test", DurationValue: 1, DurationUnit: model.SubscriptionDurationMonth}
	require.NoError(t, db.Create(plan).Error)

	paymentSetting := operation_setting.GetPaymentSetting()
	oldConfirmed := paymentSetting.ComplianceConfirmed
	oldVersion := paymentSetting.ComplianceTermsVersion
	oldAPISecret := setting.StripeApiSecret
	oldWebhookSecret := setting.StripeWebhookSecret
	oldCreator := createStripeSubscriptionSession
	paymentSetting.ComplianceConfirmed = true
	paymentSetting.ComplianceTermsVersion = operation_setting.CurrentComplianceTermsVersion
	setting.StripeApiSecret = "sk_test_fake"
	setting.StripeWebhookSecret = "whsec_fake"
	t.Cleanup(func() {
		paymentSetting.ComplianceConfirmed = oldConfirmed
		paymentSetting.ComplianceTermsVersion = oldVersion
		setting.StripeApiSecret = oldAPISecret
		setting.StripeWebhookSecret = oldWebhookSecret
		createStripeSubscriptionSession = oldCreator
		sqlDB, dbErr := db.DB()
		if dbErr == nil {
			_ = sqlDB.Close()
		}
	})
	return db, user, plan
}

func requestStripeSubscription(t *testing.T, userID, planID int) *httptest.ResponseRecorder {
	t.Helper()
	recorder := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(recorder)
	ctx.Request = httptest.NewRequest(http.MethodPost, "/api/subscription/stripe/pay", bytes.NewBufferString(fmt.Sprintf(`{"plan_id":%d}`, planID)))
	ctx.Request.Header.Set("Content-Type", "application/json")
	ctx.Set("id", userID)
	SubscriptionRequestStripePay(ctx)
	return recorder
}

func TestSubscriptionRequestStripePay_PersistsOrderBeforeSessionCreation(t *testing.T) {
	db, user, plan := setupStripeSubscriptionControllerTest(t)
	createStripeSubscriptionSession = func(referenceID, customerID, email, priceID string) (string, error) {
		var order model.SubscriptionOrder
		require.NoError(t, db.Where("trade_no = ?", referenceID).First(&order).Error)
		assert.Equal(t, model.PaymentProviderStripe, order.PaymentProvider)
		assert.Equal(t, common.TopUpStatusPending, order.Status)
		assert.Equal(t, user.Id, order.UserId)
		assert.Equal(t, plan.Id, order.PlanId)
		assert.Equal(t, user.Email, email)
		assert.Equal(t, plan.StripePriceId, priceID)
		return "https://checkout.stripe.test/session", nil
	}

	recorder := requestStripeSubscription(t, user.Id, plan.Id)
	assert.Equal(t, http.StatusOK, recorder.Code)
	assert.Contains(t, recorder.Body.String(), `"message":"success"`)
	assert.Contains(t, recorder.Body.String(), "https://checkout.stripe.test/session")
}

func TestSubscriptionRequestStripePay_ExpiresOrderWhenSessionCreationFailsAndAllowsRetry(t *testing.T) {
	db, user, plan := setupStripeSubscriptionControllerTest(t)
	calls := 0
	createStripeSubscriptionSession = func(referenceID, customerID, email, priceID string) (string, error) {
		calls++
		if calls == 1 {
			return "", errors.New("stripe unavailable")
		}
		return "https://checkout.stripe.test/retry", nil
	}

	first := requestStripeSubscription(t, user.Id, plan.Id)
	assert.Contains(t, first.Body.String(), "拉起支付失败")
	var failedOrder model.SubscriptionOrder
	require.NoError(t, db.Order("id asc").First(&failedOrder).Error)
	assert.Equal(t, common.TopUpStatusExpired, failedOrder.Status)
	assert.Equal(t, model.PaymentProviderStripe, failedOrder.PaymentProvider)

	second := requestStripeSubscription(t, user.Id, plan.Id)
	assert.Contains(t, second.Body.String(), `"message":"success"`)
	var orders []model.SubscriptionOrder
	require.NoError(t, db.Order("id asc").Find(&orders).Error)
	require.Len(t, orders, 2)
	assert.NotEqual(t, orders[0].TradeNo, orders[1].TradeNo)
	assert.Equal(t, common.TopUpStatusPending, orders[1].Status)
	assert.Equal(t, model.PaymentProviderStripe, orders[1].PaymentProvider)
}
