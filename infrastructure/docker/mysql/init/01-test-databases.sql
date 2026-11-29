-- Go tests create one database per package, named cybercompass_test_<package> (testkit.NewDB),
-- so packages run in parallel without sharing state and tests never touch development data.
GRANT ALL PRIVILEGES ON `cybercompass\_test\_%`.* TO 'cybercompass'@'%';
FLUSH PRIVILEGES;
