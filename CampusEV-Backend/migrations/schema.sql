-- CampusEV MySQL schema V2 (utf8mb4)

CREATE TABLE IF NOT EXISTS ev_school (
    id BIGINT AUTO_INCREMENT PRIMARY KEY,
    name VARCHAR(64) NOT NULL,
    code VARCHAR(32) NOT NULL,
    create_time DATETIME NOT NULL
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS ev_campus (
    id BIGINT AUTO_INCREMENT PRIMARY KEY,
    school_id BIGINT NOT NULL,
    name VARCHAR(64) NOT NULL,
    address VARCHAR(256) NOT NULL DEFAULT '',
    longitude DECIMAL(10,6) NOT NULL DEFAULT 0,
    latitude DECIMAL(10,6) NOT NULL DEFAULT 0,
    create_time DATETIME NOT NULL,
    KEY idx_school (school_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS sys_user (
    user_id BIGINT AUTO_INCREMENT PRIMARY KEY,
    user_name VARCHAR(64) NOT NULL DEFAULT '',
    nick_name VARCHAR(64) NOT NULL DEFAULT '',
    phonenumber VARCHAR(20) NOT NULL,
    password VARCHAR(255) NOT NULL DEFAULT '',
    avatar VARCHAR(512) NOT NULL DEFAULT '',
    email VARCHAR(128) NOT NULL DEFAULT '',
    sex CHAR(1) NOT NULL DEFAULT '0',
    status CHAR(1) NOT NULL DEFAULT '0',
    school_id BIGINT NOT NULL DEFAULT 1,
    campus_id BIGINT NOT NULL DEFAULT 1,
    create_time DATETIME NOT NULL,
    UNIQUE KEY uk_phone (phonenumber),
    KEY idx_user_name (user_name)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS ev_admin (
    id BIGINT AUTO_INCREMENT PRIMARY KEY,
    username VARCHAR(64) NOT NULL,
    password VARCHAR(255) NOT NULL,
    nickname VARCHAR(64) NOT NULL DEFAULT '',
    create_time DATETIME NOT NULL,
    UNIQUE KEY uk_username (username)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS ev_station (
    station_id BIGINT AUTO_INCREMENT PRIMARY KEY,
    station_name VARCHAR(128) NOT NULL,
    address VARCHAR(256) NOT NULL DEFAULT '',
    longitude DECIMAL(10,6) NOT NULL DEFAULT 0,
    latitude DECIMAL(10,6) NOT NULL DEFAULT 0,
    electricity_price DECIMAL(10,2) NOT NULL DEFAULT 1.00,
    pic_path VARCHAR(512) NOT NULL DEFAULT '',
    status CHAR(1) NOT NULL DEFAULT '0',
    campus_id BIGINT NOT NULL DEFAULT 1,
    covered TINYINT NOT NULL DEFAULT 0,
    create_time DATETIME NOT NULL,
    KEY idx_campus (campus_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS ev_pile (
    pile_id BIGINT AUTO_INCREMENT PRIMARY KEY,
    station_id BIGINT NOT NULL,
    pile_name VARCHAR(64) NOT NULL,
    pile_no VARCHAR(32) NOT NULL,
    pile_type CHAR(1) NOT NULL DEFAULT '2',
    pile_state INT NOT NULL DEFAULT 3,
    voltage INT NOT NULL DEFAULT 1,
    rate INT NOT NULL DEFAULT 2,
    capacity DECIMAL(10,2) NOT NULL DEFAULT 0.24,
    addr VARCHAR(256) NOT NULL DEFAULT '',
    franchisees VARCHAR(128) NOT NULL DEFAULT '',
    license_tag VARCHAR(32) NOT NULL DEFAULT '',
    create_time DATETIME NOT NULL,
    KEY idx_station (station_id),
    KEY idx_state (pile_state)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS ev_vehicle (
    car_id BIGINT AUTO_INCREMENT PRIMARY KEY,
    car_name VARCHAR(64) NOT NULL,
    car_models VARCHAR(64) NOT NULL DEFAULT '',
    license_tag VARCHAR(32) NOT NULL DEFAULT '',
    frame_number VARCHAR(64) NOT NULL DEFAULT '',
    total_power INT NOT NULL DEFAULT 0,
    total_torque INT NOT NULL DEFAULT 0,
    battery_capacity DECIMAL(10,2) NOT NULL DEFAULT 1.00,
    battery_brand VARCHAR(64) NOT NULL DEFAULT '',
    consume_electricity DECIMAL(10,2) NOT NULL DEFAULT 0,
    standard_total_mileage INT NOT NULL DEFAULT 80,
    drive_type VARCHAR(32) NOT NULL DEFAULT '',
    conductor INT NOT NULL DEFAULT 0,
    wheelbase INT NOT NULL DEFAULT 0,
    curb_weight INT NOT NULL DEFAULT 0,
    trunk_volume INT NOT NULL DEFAULT 0,
    the_brand_of_the_vehicle VARCHAR(64) NOT NULL DEFAULT '',
    unique_identification_of_the_vehicle VARCHAR(64) NOT NULL DEFAULT '',
    image_paths JSON,
    status INT NOT NULL DEFAULT 1,
    current_station_id BIGINT NULL,
    longitude DECIMAL(10,6) NOT NULL DEFAULT 0,
    latitude DECIMAL(10,6) NOT NULL DEFAULT 0,
    campus_id BIGINT NOT NULL DEFAULT 1,
    plate_city VARCHAR(32) NOT NULL DEFAULT '福州',
    plate_nature TINYINT NOT NULL DEFAULT 1,
    monthly_rent_price DECIMAL(10,2) NOT NULL DEFAULT 600.00,
    condition_label VARCHAR(32) NOT NULL DEFAULT '良好',
    rent_user_id BIGINT NULL,
    rent_expire_time DATETIME NULL,
    owner_user_id BIGINT NULL,
    remark VARCHAR(256) NOT NULL DEFAULT '',
    health_score INT NOT NULL DEFAULT 80,
    health_label VARCHAR(16) NOT NULL DEFAULT '良好',
    brake_score INT NOT NULL DEFAULT 80,
    battery_soc INT NOT NULL DEFAULT 80,
    create_time DATETIME NOT NULL,
    update_time DATETIME NOT NULL,
    KEY idx_status (status),
    KEY idx_car_name (car_name),
    KEY idx_campus (campus_id),
    KEY idx_plate_nature (plate_nature),
    CONSTRAINT chk_vehicle_plate_nature CHECK (plate_nature IN (1,2)),
    CONSTRAINT chk_vehicle_monthly_rent CHECK (monthly_rent_price >= 0)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS ev_swap_cabinet (
    id BIGINT AUTO_INCREMENT PRIMARY KEY,
    cabinet_no VARCHAR(32) NOT NULL,
    name VARCHAR(128) NOT NULL,
    campus_id BIGINT NOT NULL DEFAULT 1,
    station_id BIGINT NULL,
    address VARCHAR(256) NOT NULL DEFAULT '',
    longitude DECIMAL(10,6) NOT NULL DEFAULT 0,
    latitude DECIMAL(10,6) NOT NULL DEFAULT 0,
    status TINYINT NOT NULL DEFAULT 1,
    create_time DATETIME NOT NULL,
    UNIQUE KEY uk_cabinet_no (cabinet_no),
    KEY idx_campus (campus_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS ev_battery (
    battery_id BIGINT AUTO_INCREMENT PRIMARY KEY,
    battery_no VARCHAR(64) NOT NULL,
    capacity DECIMAL(10,2) NOT NULL DEFAULT 1.00,
    soc INT NOT NULL DEFAULT 100,
    health INT NOT NULL DEFAULT 100,
    status INT NOT NULL DEFAULT 1,
    vehicle_id BIGINT NULL,
    station_id BIGINT NULL,
    cabinet_id BIGINT NULL,
    UNIQUE KEY uk_battery_no (battery_no),
    KEY idx_cabinet (cabinet_id),
    KEY idx_vehicle (vehicle_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS ev_battery_swap (
    swap_id BIGINT AUTO_INCREMENT PRIMARY KEY,
    swap_no VARCHAR(64) NOT NULL,
    user_id BIGINT NOT NULL,
    vehicle_id BIGINT NOT NULL,
    old_battery_id BIGINT NOT NULL,
    new_battery_id BIGINT NOT NULL,
    station_id BIGINT NOT NULL,
    cabinet_id BIGINT NULL,
    amount DECIMAL(10,2) NOT NULL DEFAULT 0,
    payment_method VARCHAR(32) NOT NULL DEFAULT '',
    status TINYINT NOT NULL DEFAULT 1,
    swap_time DATETIME NOT NULL,
    KEY idx_user (user_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS ev_brake_rating (
    id BIGINT AUTO_INCREMENT PRIMARY KEY,
    user_id BIGINT NOT NULL,
    car_id BIGINT NOT NULL,
    ride_id BIGINT NOT NULL,
    score TINYINT NOT NULL,
    comment VARCHAR(255) NOT NULL DEFAULT '',
    create_time DATETIME NOT NULL,
    UNIQUE KEY uk_ride (ride_id),
    KEY idx_car (car_id),
    CONSTRAINT chk_brake_score CHECK (score BETWEEN 1 AND 5)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS ev_charging_order (
    order_id BIGINT AUTO_INCREMENT PRIMARY KEY,
    order_no VARCHAR(64) NOT NULL,
    user_id BIGINT NOT NULL,
    car_id BIGINT NOT NULL,
    station_id BIGINT NOT NULL,
    pile_id BIGINT NOT NULL,
    order_type INT NOT NULL DEFAULT 1,
    charged_quantity DECIMAL(10,2) NOT NULL DEFAULT 0,
    charging_duration DECIMAL(10,2) NOT NULL DEFAULT 0,
    estimated_remaining_duration DECIMAL(10,2) NOT NULL DEFAULT 0,
    electricity_cost DECIMAL(10,2) NOT NULL DEFAULT 0,
    service_fee DECIMAL(10,2) NOT NULL DEFAULT 0,
    total_amount DECIMAL(10,2) NOT NULL DEFAULT 0,
    payment_amount DECIMAL(10,2) NOT NULL DEFAULT 0,
    payment_method VARCHAR(32) NOT NULL DEFAULT '',
    begin_time DATETIME NULL,
    end_time DATETIME NULL,
    payment_time DATETIME NULL,
    cancel_time DATETIME NULL,
    cancel_reason VARCHAR(32) NOT NULL DEFAULT '',
    create_time DATETIME NOT NULL,
    UNIQUE KEY uk_order_no (order_no),
    KEY idx_user (user_id),
    KEY idx_car (car_id),
    CONSTRAINT chk_charging_order_type CHECK (order_type IN (1,2,3,4))
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS ev_ride_order (
    ride_id BIGINT AUTO_INCREMENT PRIMARY KEY,
    ride_no VARCHAR(64) NOT NULL,
    user_id BIGINT NOT NULL,
    car_id BIGINT NOT NULL,
    campus_id BIGINT NOT NULL DEFAULT 1,
    start_station_id BIGINT NULL,
    end_station_id BIGINT NULL,
    start_time DATETIME NULL,
    end_time DATETIME NULL,
    duration_min DECIMAL(10,2) NOT NULL DEFAULT 0,
    distance_km DECIMAL(10,2) NOT NULL DEFAULT 0,
    amount DECIMAL(10,2) NOT NULL DEFAULT 0,
    status INT NOT NULL DEFAULT 1,
    fee_mode VARCHAR(16) NOT NULL DEFAULT 'BALANCE',
    payment_method VARCHAR(32) NOT NULL DEFAULT '',
    user_pass_id BIGINT NULL,
    payment_time DATETIME NULL,
    cancel_time DATETIME NULL,
    cancel_reason VARCHAR(32) NOT NULL DEFAULT '',
    create_time DATETIME NOT NULL,
    UNIQUE KEY uk_ride_no (ride_no),
    KEY idx_user (user_id),
    CONSTRAINT chk_ride_order_status CHECK (status IN (1,2,3,4))
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS ev_wallet (
    user_id BIGINT PRIMARY KEY,
    balance DECIMAL(12,2) NOT NULL DEFAULT 0,
    updated_at DATETIME NOT NULL,
    CONSTRAINT chk_wallet_balance CHECK (balance >= 0)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS ev_wallet_txn (
    id BIGINT AUTO_INCREMENT PRIMARY KEY,
    txn_no VARCHAR(64) NOT NULL,
    user_id BIGINT NOT NULL,
    txn_type TINYINT NOT NULL,
    amount DECIMAL(12,2) NOT NULL,
    balance_before DECIMAL(12,2) NOT NULL,
    balance_after DECIMAL(12,2) NOT NULL,
    channel VARCHAR(32) NOT NULL DEFAULT '',
    ref_type VARCHAR(32) NOT NULL DEFAULT '',
    ref_id BIGINT NULL,
    remark VARCHAR(255) NOT NULL DEFAULT '',
    create_time DATETIME NOT NULL,
    UNIQUE KEY uk_txn_no (txn_no),
    KEY idx_user (user_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS ev_pass_product (
    id BIGINT AUTO_INCREMENT PRIMARY KEY,
    name VARCHAR(64) NOT NULL,
    count INT NOT NULL,
    valid_days INT NOT NULL,
    price DECIMAL(10,2) NOT NULL,
    description VARCHAR(255) NOT NULL DEFAULT '',
    active TINYINT NOT NULL DEFAULT 1,
    sort INT NOT NULL DEFAULT 0,
    create_time DATETIME NOT NULL,
    CONSTRAINT chk_pass_product CHECK (price >= 0 AND count > 0 AND valid_days > 0)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS ev_user_pass (
    id BIGINT AUTO_INCREMENT PRIMARY KEY,
    user_id BIGINT NOT NULL,
    product_id BIGINT NULL,
    name VARCHAR(64) NOT NULL,
    kind TINYINT NOT NULL,
    vehicle_id BIGINT NULL,
    total_count INT NOT NULL DEFAULT 0,
    remaining_count INT NOT NULL DEFAULT 0,
    start_time DATETIME NOT NULL,
    expire_time DATETIME NOT NULL,
    status TINYINT NOT NULL DEFAULT 1,
    create_time DATETIME NOT NULL,
    KEY idx_user (user_id),
    CONSTRAINT chk_user_pass CHECK (kind IN (1,2) AND remaining_count >= 0)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS ev_pass_usage (
    id BIGINT AUTO_INCREMENT PRIMARY KEY,
    user_id BIGINT NOT NULL,
    user_pass_id BIGINT NOT NULL,
    ride_id BIGINT NOT NULL,
    used_at DATETIME NOT NULL,
    KEY idx_user (user_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS ev_credit_account (
    user_id BIGINT PRIMARY KEY,
    score INT NOT NULL DEFAULT 100,
    academic_year VARCHAR(16) NOT NULL DEFAULT '',
    updated_at DATETIME NOT NULL,
    CONSTRAINT chk_credit_score CHECK (score >= 0 AND score <= 100)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS ev_credit_log (
    id BIGINT AUTO_INCREMENT PRIMARY KEY,
    user_id BIGINT NOT NULL,
    change_amount INT NOT NULL,
    before_score INT NOT NULL,
    after_score INT NOT NULL,
    type TINYINT NOT NULL,
    reason VARCHAR(255) NOT NULL DEFAULT '',
    ref_type VARCHAR(32) NOT NULL DEFAULT '',
    ref_id BIGINT NULL,
    operator VARCHAR(64) NOT NULL DEFAULT '',
    create_time DATETIME NOT NULL,
    KEY idx_user (user_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS ev_credit_rule (
    id BIGINT AUTO_INCREMENT PRIMARY KEY,
    code VARCHAR(64) NOT NULL,
    name VARCHAR(128) NOT NULL,
    category TINYINT NOT NULL,
    points INT NOT NULL,
    description VARCHAR(255) NOT NULL DEFAULT '',
    enabled TINYINT NOT NULL DEFAULT 1,
    create_time DATETIME NOT NULL,
    UNIQUE KEY uk_code (code)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS ev_learning_video (
    id BIGINT AUTO_INCREMENT PRIMARY KEY,
    title VARCHAR(128) NOT NULL,
    description VARCHAR(512) NOT NULL DEFAULT '',
    duration_sec INT NOT NULL,
    points INT NOT NULL,
    cover VARCHAR(512) NOT NULL DEFAULT '',
    video_url VARCHAR(512) NOT NULL DEFAULT '',
    enabled TINYINT NOT NULL DEFAULT 1,
    sort INT NOT NULL DEFAULT 0,
    create_time DATETIME NOT NULL
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS ev_learning_record (
    id BIGINT AUTO_INCREMENT PRIMARY KEY,
    user_id BIGINT NOT NULL,
    video_id BIGINT NOT NULL,
    points INT NOT NULL,
    create_time DATETIME NOT NULL,
    KEY idx_user_time (user_id, create_time)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS ev_realname (
    id BIGINT AUTO_INCREMENT PRIMARY KEY,
    user_id BIGINT NOT NULL,
    id_type TINYINT NOT NULL,
    real_name VARCHAR(64) NOT NULL DEFAULT '',
    id_number VARCHAR(64) NOT NULL DEFAULT '',
    id_front_img VARCHAR(512) NOT NULL DEFAULT '',
    id_back_img VARCHAR(512) NOT NULL DEFAULT '',
    student_no VARCHAR(64) NOT NULL DEFAULT '',
    school_id BIGINT NOT NULL DEFAULT 1,
    campus_id BIGINT NOT NULL DEFAULT 1,
    student_card_img VARCHAR(512) NOT NULL DEFAULT '',
    status TINYINT NOT NULL DEFAULT 0,
    reject_reason VARCHAR(255) NOT NULL DEFAULT '',
    reviewer VARCHAR(64) NOT NULL DEFAULT '',
    reviewed_at DATETIME NULL,
    create_time DATETIME NOT NULL,
    update_time DATETIME NOT NULL,
    UNIQUE KEY uk_user (user_id),
    KEY idx_student_no (student_no),
    CONSTRAINT chk_realname_id_type CHECK (id_type IN (1,2))
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS ev_driver_license (
    id BIGINT AUTO_INCREMENT PRIMARY KEY,
    user_id BIGINT NOT NULL,
    license_no VARCHAR(64) NOT NULL DEFAULT '',
    license_class CHAR(1) NOT NULL DEFAULT 'D',
    valid_from DATE NULL,
    valid_until DATE NULL,
    image_path VARCHAR(512) NOT NULL DEFAULT '',
    status TINYINT NOT NULL DEFAULT 0,
    reject_reason VARCHAR(255) NOT NULL DEFAULT '',
    reviewer VARCHAR(64) NOT NULL DEFAULT '',
    reviewed_at DATETIME NULL,
    create_time DATETIME NOT NULL,
    update_time DATETIME NOT NULL,
    KEY idx_user (user_id),
    CONSTRAINT chk_driver_license_status CHECK (status IN (0,1,2,3))
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS ev_rfid_pass (
    id BIGINT AUTO_INCREMENT PRIMARY KEY,
    pass_no VARCHAR(64) NOT NULL,
    user_id BIGINT NOT NULL,
    status TINYINT NOT NULL DEFAULT 0,
    remark VARCHAR(255) NOT NULL DEFAULT '',
    issued_at DATETIME NULL,
    create_time DATETIME NOT NULL,
    update_time DATETIME NOT NULL,
    UNIQUE KEY uk_pass_no (pass_no),
    KEY idx_user (user_id),
    CONSTRAINT chk_rfid_pass_status CHECK (status IN (0,1,2,3))
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS ev_private_vehicle (
    id BIGINT AUTO_INCREMENT PRIMARY KEY,
    user_id BIGINT NOT NULL,
    plate_city VARCHAR(32) NOT NULL DEFAULT '福州',
    plate_no VARCHAR(32) NOT NULL,
    brand VARCHAR(64) NOT NULL,
    model VARCHAR(64) NOT NULL,
    color VARCHAR(32) NOT NULL DEFAULT '',
    vin VARCHAR(64) NOT NULL DEFAULT '',
    rfid_pass_id BIGINT NOT NULL,
    status TINYINT NOT NULL DEFAULT 1,
    create_time DATETIME NOT NULL,
    UNIQUE KEY uk_rfid (rfid_pass_id),
    KEY idx_user (user_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS ev_rfid_access_log (
    id BIGINT AUTO_INCREMENT PRIMARY KEY,
    pass_id BIGINT NOT NULL,
    campus_id BIGINT NOT NULL,
    gate_name VARCHAR(64) NOT NULL,
    direction TINYINT NOT NULL,
    access_time DATETIME NOT NULL,
    KEY idx_pass (pass_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS ev_speed_period (
    id BIGINT AUTO_INCREMENT PRIMARY KEY,
    campus_id BIGINT NULL,
    name VARCHAR(64) NOT NULL,
    days_of_week VARCHAR(32) NOT NULL DEFAULT '1,2,3,4,5',
    start_time TIME NOT NULL,
    end_time TIME NOT NULL,
    max_speed INT NOT NULL DEFAULT 20,
    enabled TINYINT NOT NULL DEFAULT 1,
    create_time DATETIME NOT NULL
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS ev_car_mileage (
    mileage_id BIGINT AUTO_INCREMENT PRIMARY KEY,
    car_id BIGINT NOT NULL,
    car_mileage DECIMAL(10,2) NOT NULL,
    record_month INT NOT NULL,
    create_time DATETIME NOT NULL,
    KEY idx_car (car_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS ev_maintenance_station (
    id BIGINT AUTO_INCREMENT PRIMARY KEY,
    service_station_name VARCHAR(128) NOT NULL,
    city VARCHAR(64) NOT NULL DEFAULT '',
    address VARCHAR(256) NOT NULL DEFAULT '',
    phone VARCHAR(32) NOT NULL DEFAULT '',
    create_time DATETIME NOT NULL
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS ev_maintenance_plan (
    id BIGINT AUTO_INCREMENT PRIMARY KEY,
    station_id BIGINT NOT NULL,
    plan_name VARCHAR(128) NOT NULL,
    maintenance_type INT NOT NULL DEFAULT 0,
    price DECIMAL(10,2) NOT NULL DEFAULT 0,
    duration INT NOT NULL DEFAULT 1,
    create_time DATETIME NOT NULL
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS ev_maintenance_appointment (
    id BIGINT AUTO_INCREMENT PRIMARY KEY,
    appoint_no VARCHAR(64) NOT NULL,
    user_id BIGINT NOT NULL,
    car_id BIGINT NOT NULL,
    station_id BIGINT NOT NULL,
    station_name VARCHAR(128) NOT NULL DEFAULT '',
    customer_name VARCHAR(64) NOT NULL DEFAULT '',
    customer_phone VARCHAR(32) NOT NULL DEFAULT '',
    maintenance_time DATETIME NULL,
    status INT NOT NULL DEFAULT 0,
    total_price DECIMAL(10,2) NOT NULL DEFAULT 0,
    plan_id BIGINT NULL,
    payment_method VARCHAR(32) NOT NULL DEFAULT '',
    payment_time DATETIME NULL,
    repair_note VARCHAR(255) NOT NULL DEFAULT '',
    create_time DATETIME NOT NULL,
    KEY idx_user (user_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS ev_tire_pressure (
    id BIGINT AUTO_INCREMENT PRIMARY KEY,
    car_id BIGINT NOT NULL,
    tire_position VARCHAR(32) NOT NULL,
    pressure DECIMAL(10,2) NOT NULL,
    temperature DECIMAL(10,2) NOT NULL DEFAULT 25,
    warning_level INT NOT NULL DEFAULT 0,
    create_time DATETIME NOT NULL,
    KEY idx_car (car_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS ev_weather (
    id BIGINT AUTO_INCREMENT PRIMARY KEY,
    city VARCHAR(64) NOT NULL,
    weather_date DATE NOT NULL,
    weather VARCHAR(64) NOT NULL DEFAULT '',
    temperature VARCHAR(32) NOT NULL DEFAULT '',
    wind VARCHAR(64) NOT NULL DEFAULT '',
    humidity VARCHAR(32) NOT NULL DEFAULT '',
    KEY idx_city_date (city, weather_date)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS ev_city (
    id BIGINT AUTO_INCREMENT PRIMARY KEY,
    code VARCHAR(16) NOT NULL,
    name VARCHAR(64) NOT NULL,
    province VARCHAR(64) NOT NULL DEFAULT ''
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS ev_sms_code (
    id BIGINT AUTO_INCREMENT PRIMARY KEY,
    phone VARCHAR(20) NOT NULL,
    code VARCHAR(8) NOT NULL,
    expire_time DATETIME NOT NULL,
    used TINYINT NOT NULL DEFAULT 0,
    KEY idx_phone (phone)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS ev_home_pile (
    id BIGINT AUTO_INCREMENT PRIMARY KEY,
    user_id BIGINT NOT NULL,
    pile_no VARCHAR(32) NOT NULL,
    name VARCHAR(64) NOT NULL DEFAULT '',
    power DECIMAL(10,2) NOT NULL DEFAULT 0.24,
    status INT NOT NULL DEFAULT 1,
    create_time DATETIME NOT NULL
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS ev_home_pile_share (
    id BIGINT AUTO_INCREMENT PRIMARY KEY,
    home_pile_id BIGINT NOT NULL,
    owner_user_id BIGINT NOT NULL,
    address VARCHAR(256) NOT NULL DEFAULT '',
    price DECIMAL(10,2) NOT NULL DEFAULT 1.00,
    available INT NOT NULL DEFAULT 1,
    create_time DATETIME NOT NULL
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS ev_order_lock (
    id BIGINT AUTO_INCREMENT PRIMARY KEY,
    user_id BIGINT NOT NULL,
    vehicle_id BIGINT NOT NULL,
    order_type VARCHAR(16) NOT NULL,
    order_id BIGINT NOT NULL,
    locked_at DATETIME NOT NULL,
    expire_at DATETIME NOT NULL,
    status TINYINT NOT NULL DEFAULT 1,
    release_reason VARCHAR(16) NOT NULL DEFAULT '',
    release_time DATETIME NULL,
    KEY idx_vehicle_status (vehicle_id, status),
    KEY idx_user_status (user_id, status),
    KEY idx_status_expire (status, expire_at),
    CONSTRAINT chk_order_lock_status CHECK (status IN (0,1))
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS ev_fault_report (
    id BIGINT AUTO_INCREMENT PRIMARY KEY,
    report_no VARCHAR(64) NOT NULL,
    user_id BIGINT NOT NULL,
    car_id BIGINT NOT NULL,
    order_id BIGINT NULL,
    source VARCHAR(16) NOT NULL DEFAULT 'scan',
    fault_type TINYINT NOT NULL,
    description VARCHAR(512) NOT NULL,
    images TEXT,
    location_text VARCHAR(256) NOT NULL DEFAULT '',
    latitude DECIMAL(10,6) NULL,
    longitude DECIMAL(10,6) NULL,
    status TINYINT NOT NULL DEFAULT 0,
    handler VARCHAR(64) NOT NULL DEFAULT '',
    handle_remark VARCHAR(255) NOT NULL DEFAULT '',
    create_time DATETIME NOT NULL,
    update_time DATETIME NOT NULL,
    UNIQUE KEY uk_report_no (report_no),
    KEY idx_user (user_id),
    KEY idx_status (status),
    CONSTRAINT chk_fault_status CHECK (status IN (0,1,2,3)),
    CONSTRAINT chk_fault_type CHECK (fault_type BETWEEN 1 AND 6)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;