# はじめに

goでDockerの基本機能を再現してみました。

namespaceで隔離、cgroups v2で動くプロセス数の制御、OverlayFSで書き込み可能な部分と読み取り専用の部分の重ね合わせ、Networkingでコンテナから外にアクセスできるようにしてあります。

# 開発環境

- Ubuntu 24.04
- go version 1.23.4
- docker(ルートファイルシステムの作成に使用)
- root権限(Namespaceの操作のため)

# 準備

## ファイル周りの設定
```sh
$ mkdir work upper merged rootfs
$ docker export $(docker create alpine) | tar -C rootfs -xf -
$ go build -o chibitainer main.go
```

## ネットワーク周りの設定
```sh
$ sudo sysctl -w net.ipv4.ip_forward=1
$ sudo iptables -t nat -A POSTROUTING -s 10.0.0.0/24 -j MASQUERADE
```

# 動かし方
```sh
$ sudo ./chibitainer run /bin/sh
or
$ sudo ./chibitainer run --hostname myserver --pids 10 --ip 10.0.0.50 /bin/sh
```
