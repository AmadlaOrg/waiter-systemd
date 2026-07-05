# waiter-systemd

Waiter engine plugin for managing native binaries as systemd services. Unlike the container-based engine plugins (waiter-podman, waiter-docker, waiter-quadlet), this plugin manages non-containerized applications directly via systemd unit files.

## Prerequisites

- systemd
- `systemctl` in PATH

## Usage

```bash
# Show plugin info
waiter-systemd info

# Deploy a service from entity file
waiter-systemd deploy -f service.yaml --name myapp --port 8080

# Stop a service
waiter-systemd stop myapp

# Start a service
waiter-systemd start myapp

# Check status
waiter-systemd status myapp
```

## Entity Example

```yaml
_type: amadla.org/entity/service@v1.0.0
_body:
  name: myapp
  exec_start: /opt/myapp/bin/myapp serve --port 8080
  working_directory: /opt/myapp
  user: appuser
  group: appgroup
  port: 8080
  environment:
    LOG_LEVEL: info
    DATABASE_URL: postgres://localhost/myapp
  restart: always
  restart_sec: 5
  limit_nofile: 65536
  memory_max: 512M
```

## Blue-Green with systemd

For blue-green deployments, waiter core creates two service instances (e.g., `myapp-blue.service`, `myapp-green.service`) and coordinates with a proxy plugin for traffic switching.
