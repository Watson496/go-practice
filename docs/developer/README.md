# 開発者向けドキュメント

Go Practiceの実装を変更する開発者向けの案内である。チュートリアルではGoのAPIサーバーとViteを起動し、ブラウザから対局を作成する。

## チュートリアル

- [開発環境での対局作成](tutorials/first-local-game.md)

## How-toガイド

- [本番用のビルド](how-to/build.md)
- [テストと静的検査の実行](how-to/validate-changes.md)
- [デバッグログの確認](how-to/debug-logs.md)
- [GitHub Releaseでの配布](how-to/release.md)

## リファレンス

- [ビルド環境](reference/build-environment.md)
- [開発コマンドと起動オプション](reference/commands.md)
- [HTTP APIのエラー応答](reference/http-errors.md)

## 解説

- [コード品質の考え方](explanation/code-quality.md)
- [静的検査の運用](explanation/static-analysis.md)
- [ブラウザ・MCP・Goサーバーの関係](explanation/architecture.md)
- [段級位AIの着手選択](explanation/ranked-ai.md)
- [局面の同期と操作の競合](explanation/position-synchronization.md)
- [対局の保存と復元](explanation/persistence.md)
- [テストのアーキテクチャ](explanation/test-architecture.md)
- [ドキュメントの構成と書き方](explanation/documentation.md)
