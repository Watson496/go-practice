# KataGoの実行ファイル・モデル・解析設定の指定

KataGoを自動検出できない場合は、`--katago`で実行ファイル、`--model`でモデル、`--human-model`でHumanSLモデル、`--config`で解析設定を指定します。例のパスを手元のファイルに置き換え、アーカイブを展開したディレクトリで実行します。

```sh
./bin/go-practice serve \
  --katago /path/to/katago \
  --model /path/to/model.bin.gz \
  --human-model /path/to/b18c384nbt-humanv0.bin.gz \
  --config /path/to/analysis.cfg
```

[KataGoのリリース](https://github.com/lightvector/KataGo/releases/tag/v1.15.0)からHumanSLモデルの `b18c384nbt-humanv0.bin.gz` を取得し、`~/Library/Application Support/KataGo/models/` に置くと自動検出されます。別の場所や名前を使う場合は `--human-model /path/to/b18c384nbt-humanv0.bin.gz` を指定します。
