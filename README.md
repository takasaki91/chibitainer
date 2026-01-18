# はじめに

goでDockerの基本機能を再現してみました

```sh
$ go build -o chibitainer main.go

$ sudo ./chibitainer run /bin/sh
or
$ sudo ./chibitainer run --hostname myserver --pids 10 --ip 10.0.0.50 /bin/sh
```
