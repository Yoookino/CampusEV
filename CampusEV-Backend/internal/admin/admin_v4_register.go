package admin

import "net/http"

func (a *Admin) registerV4(mux *http.ServeMux) {
	mux.HandleFunc("GET /admin/stations/new", a.StationForm)
	mux.HandleFunc("GET /admin/stations/edit", a.StationForm)
	mux.HandleFunc("GET /admin/piles/new", a.PileForm)
	mux.HandleFunc("GET /admin/piles/edit", a.PileForm)
	mux.HandleFunc("POST /admin/piles/save", a.PileSave)
	mux.HandleFunc("POST /admin/piles/delete", a.PileDelete)

	mux.HandleFunc("GET /admin/charging-orders/new", a.ChargingOrderForm)
	mux.HandleFunc("GET /admin/charging-orders/edit", a.ChargingOrderForm)
	mux.HandleFunc("GET /admin/charging-orders/detail", a.ChargingOrderDetail)
	mux.HandleFunc("POST /admin/charging-orders/save", a.ChargingOrderSave)
	mux.HandleFunc("POST /admin/charging-orders/delete", a.ChargingOrderDelete)

	mux.HandleFunc("GET /admin/ride-orders/new", a.RideOrderForm)
	mux.HandleFunc("GET /admin/ride-orders/edit", a.RideOrderForm)
	mux.HandleFunc("GET /admin/ride-orders/detail", a.RideOrderDetail)
	mux.HandleFunc("POST /admin/ride-orders/save", a.RideOrderSave)
	mux.HandleFunc("POST /admin/ride-orders/delete", a.RideOrderDelete)

	mux.HandleFunc("GET /admin/users/new", a.UserForm)
	mux.HandleFunc("GET /admin/users/edit", a.UserForm)
	mux.HandleFunc("POST /admin/users/save", a.UserSave)
	mux.HandleFunc("POST /admin/users/delete", a.UserDelete)
	mux.HandleFunc("POST /admin/users/reset-pwd", a.UserResetPwd)

	mux.HandleFunc("GET /admin/maintenance/new", a.MaintAppointForm)
	mux.HandleFunc("GET /admin/maintenance/edit", a.MaintAppointForm)
	mux.HandleFunc("POST /admin/maintenance/save", a.MaintAppointSave)
	mux.HandleFunc("POST /admin/maintenance/delete", a.MaintAppointDelete)

	mux.HandleFunc("GET /admin/maintenance-stations", a.MaintStationList)
	mux.HandleFunc("GET /admin/maintenance-stations/new", a.MaintStationForm)
	mux.HandleFunc("GET /admin/maintenance-stations/edit", a.MaintStationForm)
	mux.HandleFunc("POST /admin/maintenance-stations/save", a.MaintStationSave)
	mux.HandleFunc("POST /admin/maintenance-stations/delete", a.MaintStationDelete)

	mux.HandleFunc("GET /admin/maintenance-plans", a.MaintPlanList)
	mux.HandleFunc("GET /admin/maintenance-plans/new", a.MaintPlanForm)
	mux.HandleFunc("GET /admin/maintenance-plans/edit", a.MaintPlanForm)
	mux.HandleFunc("POST /admin/maintenance-plans/save", a.MaintPlanSave)
	mux.HandleFunc("POST /admin/maintenance-plans/delete", a.MaintPlanDelete)

	mux.HandleFunc("GET /admin/batteries/new", a.BatteryForm)
	mux.HandleFunc("GET /admin/batteries/edit", a.BatteryForm)
	mux.HandleFunc("POST /admin/batteries/save", a.BatterySave)
	mux.HandleFunc("POST /admin/batteries/delete", a.BatteryDelete)

	mux.HandleFunc("GET /admin/battery-swaps", a.BatterySwapList)
	mux.HandleFunc("GET /admin/battery-swaps/new", a.BatterySwapForm)
	mux.HandleFunc("GET /admin/battery-swaps/edit", a.BatterySwapForm)
	mux.HandleFunc("POST /admin/battery-swaps/save", a.BatterySwapSave)
	mux.HandleFunc("POST /admin/battery-swaps/delete", a.BatterySwapDelete)

	mux.HandleFunc("GET /admin/tire-pressure/new", a.TirePressureForm)
	mux.HandleFunc("GET /admin/tire-pressure/edit", a.TirePressureForm)
	mux.HandleFunc("POST /admin/tire-pressure/save", a.TirePressureSave)
	mux.HandleFunc("POST /admin/tire-pressure/delete", a.TirePressureDelete)

	mux.HandleFunc("GET /admin/fault-reports/edit", a.FaultReportForm)
	mux.HandleFunc("POST /admin/fault-reports/save", a.FaultReportSave)
	mux.HandleFunc("POST /admin/fault-reports/delete", a.FaultReportDelete)

	mux.HandleFunc("GET /admin/pass-products/new", a.PassProductForm)
	mux.HandleFunc("GET /admin/pass-products/edit", a.PassProductForm)

	mux.HandleFunc("GET /admin/credit/rules", a.CreditRulesList)
	mux.HandleFunc("GET /admin/credit/rules/new", a.CreditRuleForm)
	mux.HandleFunc("GET /admin/credit/rules/edit", a.CreditRuleForm)
	mux.HandleFunc("POST /admin/credit/rules/save", a.CreditRuleSave)
	mux.HandleFunc("POST /admin/credit/rules/delete", a.CreditRuleDelete)

	mux.HandleFunc("GET /admin/credit/videos", a.CreditVideosList)
	mux.HandleFunc("GET /admin/credit/videos/new", a.CreditVideoForm)
	mux.HandleFunc("GET /admin/credit/videos/edit", a.CreditVideoForm)
	mux.HandleFunc("POST /admin/credit/videos/save", a.CreditVideoSave)

	mux.HandleFunc("GET /admin/rfid/new", a.RFIDPassForm)
	mux.HandleFunc("GET /admin/rfid/edit", a.RFIDPassForm)
	mux.HandleFunc("POST /admin/rfid/save", a.RFIDPassSave)
	mux.HandleFunc("POST /admin/rfid/delete", a.RFIDPassDelete)

	mux.HandleFunc("GET /admin/private-vehicles", a.PrivateVehicleList)
	mux.HandleFunc("GET /admin/private-vehicles/new", a.PrivateVehicleForm)
	mux.HandleFunc("GET /admin/private-vehicles/edit", a.PrivateVehicleForm)
	mux.HandleFunc("POST /admin/private-vehicles/save", a.PrivateVehicleSave)
	mux.HandleFunc("POST /admin/private-vehicles/delete", a.PrivateVehicleDelete)

	mux.HandleFunc("GET /admin/campuses/new", a.CampusForm)
	mux.HandleFunc("GET /admin/campuses/edit", a.CampusForm)
	mux.HandleFunc("POST /admin/campuses/delete", a.CampusDelete)

	mux.HandleFunc("GET /admin/speed-periods/new", a.SpeedPeriodForm)
	mux.HandleFunc("GET /admin/speed-periods/edit", a.SpeedPeriodForm)

	mux.HandleFunc("GET /admin/wallet/transactions", a.WalletTransactions)
	mux.HandleFunc("POST /admin/wallet/adjust", a.WalletAdjust)

	mux.HandleFunc("POST /admin/realname/delete", a.RealnameDelete)
	mux.HandleFunc("POST /admin/license/delete", a.LicenseDelete)

	mux.HandleFunc("GET /admin/cities", a.CityList)
	mux.HandleFunc("GET /admin/cities/new", a.CityForm)
	mux.HandleFunc("GET /admin/cities/edit", a.CityForm)
	mux.HandleFunc("POST /admin/cities/save", a.CitySave)
	mux.HandleFunc("POST /admin/cities/delete", a.CityDelete)

	mux.HandleFunc("GET /admin/weather", a.WeatherList)
	mux.HandleFunc("GET /admin/weather/new", a.WeatherForm)
	mux.HandleFunc("GET /admin/weather/edit", a.WeatherForm)
	mux.HandleFunc("POST /admin/weather/save", a.WeatherSave)
	mux.HandleFunc("POST /admin/weather/delete", a.WeatherDelete)

	mux.HandleFunc("GET /admin/home-piles", a.HomePileList)
	mux.HandleFunc("GET /admin/home-piles/new", a.HomePileForm)
	mux.HandleFunc("GET /admin/home-piles/edit", a.HomePileForm)
	mux.HandleFunc("POST /admin/home-piles/save", a.HomePileSave)
	mux.HandleFunc("POST /admin/home-piles/delete", a.HomePileDelete)
}
