CREATE TABLE IF NOT EXISTS patients (
    id SERIAL PRIMARY KEY,
    name VARCHAR(100) NOT NULL,
    age INT NOT NULL,
    gender VARCHAR(20) NOT NULL,
    diagnosis TEXT NOT NULL,
    created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP
);

-- Seed one initial record for immediate verification
INSERT INTO patients (name, age, gender, diagnosis)
VALUES ('Arjun Sharma', 34, 'Male', 'Routine Cardiac Checkup');
