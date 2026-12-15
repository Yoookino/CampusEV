package api

import "net/http"

func Register(mux *http.ServeMux, a *API) {
	mux.HandleFunc("GET /dev-api/sms/captcha", a.SMSCaptcha)
	mux.HandleFunc("GET /dev-api/sms/captchaNoReg", a.SMSCaptchaNoReg)
	mux.HandleFunc("POST /dev-api/sms/login", a.SMSLogin)
	mux.HandleFunc("POST /dev-api/register", a.Register)
	mux.HandleFunc("POST /dev-api/login", a.PasswordLogin)
	mux.HandleFunc("GET /dev-api/getInfo", a.GetInfo)
	mux.HandleFunc("POST /dev-api/logout", a.Logout)

	mux.HandleFunc("GET /dev-api/common/school/list", a.SchoolList)
	mux.HandleFunc("GET /dev-api/common/campus/list", a.CampusList)
	mux.HandleFunc("POST /dev-api/user/campus/switch", a.CampusSwitch)

	mux.HandleFunc("GET /dev-api/wallet", a.WalletGet)
	mux.HandleFunc("GET /dev-api/wallet/transactions", a.WalletTransactions)
	mux.HandleFunc("POST /dev-api/wallet/recharge", a.WalletRecharge)

	mux.HandleFunc("GET /dev-api/pass/products", a.PassProducts)
	mux.HandleFunc("POST /dev-api/pass/buy", a.PassBuy)
	mux.HandleFunc("GET /dev-api/pass/mine", a.PassMine)
	mux.HandleFunc("POST /dev-api/rent/monthly", a.RentMonthly)

	mux.HandleFunc("GET /dev-api/credit/me", a.CreditMe)
	mux.HandleFunc("GET /dev-api/credit/logs", a.CreditLogs)
	mux.HandleFunc("GET /dev-api/credit/rules", a.CreditRules)
	mux.HandleFunc("GET /dev-api/credit/learning/videos", a.CreditLearningVideos)
	mux.HandleFunc("POST /dev-api/credit/learning/complete", a.CreditLearningComplete)

	mux.HandleFunc("POST /dev-api/common/upload", a.UploadFile)
	mux.HandleFunc("GET /dev-api/realname/me", a.RealnameMe)
	mux.HandleFunc("POST /dev-api/realname/submit", a.RealnameSubmit)
	mux.HandleFunc("GET /dev-api/license/me", a.LicenseMe)
	mux.HandleFunc("POST /dev-api/license/submit", a.LicenseSubmit)

	mux.HandleFunc("GET /dev-api/rfid/passes", a.RFIDPasses)
	mux.HandleFunc("POST /dev-api/rfid/passes/apply", a.RFIDApply)
	mux.HandleFunc("POST /dev-api/rfid/passes/{id}/lost", a.RFIDLost)
	mux.HandleFunc("POST /dev-api/rfid/passes/{id}/unlost", a.RFIDUnlost)
	mux.HandleFunc("POST /dev-api/rfid/passes/{id}/cancel", a.RFIDCancel)
	mux.HandleFunc("GET /dev-api/rfid/passes/{id}/logs", a.RFIDLogs)
	mux.HandleFunc("GET /dev-api/private-vehicles", a.PrivateVehiclesList)
	mux.HandleFunc("POST /dev-api/private-vehicles", a.PrivateVehicleCreate)
	mux.HandleFunc("DELETE /dev-api/private-vehicles/{id}", a.PrivateVehicleDelete)

	mux.HandleFunc("GET /dev-api/bs-car/car/list", a.CarList)
	mux.HandleFunc("GET /dev-api/bs-car/pressureDetection/list", a.PressureList)

	mux.HandleFunc("GET /dev-api/bs-smart-charger/station/alllist", a.StationAllList)
	mux.HandleFunc("GET /dev-api/bs-smart-charger/pile/alllist", a.PileAllList)
	mux.HandleFunc("GET /dev-api/bs-smart-charger/orders/list", a.OrdersList)
	mux.HandleFunc("POST /dev-api/bs-smart-charger/orders", a.OrdersCreate)
	mux.HandleFunc("PUT /dev-api/bs-smart-charger/orders", a.OrdersEnd)
	mux.HandleFunc("PUT /dev-api/bs-smart-charger/orders/payment", a.OrdersPayment)
	mux.HandleFunc("GET /dev-api/bs-smart-charger/orders/check", a.OrdersCheck)
	mux.HandleFunc("GET /dev-api/bs-home-charging-station/homeChargingOrders/queryRealTimeChargingData/{carId}", a.RealTimeCharging)

	mux.HandleFunc("POST /dev-api/bs-vehicle-owner/vehicle-mileage/list", a.MileageList)
	mux.HandleFunc("POST /dev-api/bs-vehicle-owner/maintenance-service-station/list", a.MaintStationList)
	mux.HandleFunc("POST /dev-api/bs-vehicle-owner/maintenance-appointment", a.MaintAppointment)
	mux.HandleFunc("GET /dev-api/bs-vehicle-owner/maintenance-appointment/list", a.MaintAppointmentList)

	mux.HandleFunc("GET /dev-api/ride/limit", a.RideLimit)
	mux.HandleFunc("GET /dev-api/ride/nearby", a.RideNearby)
	mux.HandleFunc("POST /dev-api/ride/start", a.RideStart)
	mux.HandleFunc("GET /dev-api/ride/active", a.RideActive)
	mux.HandleFunc("POST /dev-api/ride/end", a.RideEnd)
	mux.HandleFunc("POST /dev-api/ride/pay", a.RidePay)
	mux.HandleFunc("GET /dev-api/ride/orders", a.RideOrders)

	mux.HandleFunc("GET /dev-api/bs-weather-report/weather/getCurrentDayData/{city}", a.WeatherCurrent)
	mux.HandleFunc("GET /dev-api/common/city/list", a.CityList)
	mux.HandleFunc("GET /dev-api/common/province/list", a.ProvinceList)
}