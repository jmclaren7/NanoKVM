# NanoKVM フロントエンド

これは NanoKVM のウェブプロジェクトです。詳細なドキュメントについては、[Wiki](https://wiki.sipeed.com/nanokvm) を参照してください。

## 構造

```shell
src
├── api                // バックエンド API
├── assets             // 静的リソース
├── components         // 公共コンポーネント
├── i18n               // 言語リソース
├── jotai              // グローバル jotai 変数
├── lib                // ユーティリティライブラリ
├── pages              // ウェブページ
│    ├── auth             // ログインとパスワード
│    ├── desktop          // リモートデスクトップ
│    └── terminal         // ウェブターミナル
├── router.tsx         // ルーター
└── types              // 型定義
```

## ローカル開発

開発サーバーは `/api`（WebSocket を含む）を NanoKVM に転送します。ページと API が同一オリジンになるため、ログインも実機と同じように動作します。

1. `.env.development` ファイルを編集し、`NANOKVM_URL` を NanoKVM のアドレス（例: `http://192.168.0.1`）に変更します。
2. `pnpm dev` を実行してサーバーを起動し、ブラウザで http://localhost:3001/ にアクセスします。


開発中のアクセス問題を避けるため、ブラウザのキャッシュを無効にすることをお勧めします：

1. ブラウザの開発者ツールを開きます；
2. `Network` タブに移動します；
3. `Disable cache` オプションをチェックします；
4. ページをリフレッシュします。

## デプロイ

ビルド：

```shell
cd web
pnpm install
pnpm build
```

1. コンパイルが完了すると、`dist` フォルダが生成されます。
2. フォルダの名前を `web` に変更します。
3. `web` を NanoKVM の `/kvmapp/server/` にアップロードします。
4. NanoKVM で `/etc/init.d/S95nanokvm restart` を実行してサービスを再起動します。

Tips:

1. ファイルのアップロードには SSH が必要です。Web 設定で有効にすることができます: `設定 > SSH`
2. ブラウザに古いバージョンのキャッシュが残っている可能性があります。ページが開かない場合は、強制リフレッシュまたはキャッシュのクリアを試してください。
