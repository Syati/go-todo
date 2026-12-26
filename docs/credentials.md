# 本番の認証情報

本番の `DATABASE_URL` などは、[SOPS](https://github.com/getsops/sops) と [age](https://github.com/FiloSottile/age) で暗号化し、`config/credentials/production.enc.yaml` として Git で管理します。
アプリには環境変数として渡すので、[設定値の優先順位](configuration.md#設定値の優先順位)は変わりません。

リポジトリは public です。暗号化ファイルは誰でも取得でき、履歴にも残ります。
将来の解読に備え、公開鍵は耐量子鍵（`age1pq1...`）だけを使ってください。
値は暗号化されますが、キー名は平文です。

## 初期設定

```sh
rtk mise install
mkdir -p ~/.config/sops/age
chmod 700 ~/.config/sops/age
mise exec -- age-keygen -o ~/.config/sops/age/keys.txt
```

1. 秘密鍵ファイル `keys.txt` をパスワードマネージャーに控えます。失くすと復号できません。コミットもしないでください。
2. 表示された公開鍵が `age1pq1` で始まることを確認し、`.sops.yaml` の `age` に設定します。

公開鍵は `mise exec -- age-keygen -y ~/.config/sops/age/keys.txt` で再表示できます。
別の場所の秘密鍵を使う場合は `SOPS_AGE_KEY_FILE` を指定します。

## 編集

```sh
make credentials-edit
```

エディターに復号した内容が開き、保存すると暗号化されます。キーには環境変数名を使います。

```yaml
DATABASE_URL: postgres://user:password@host:5432/go_todo?sslmode=verify-full
```

編集中だけ、復号した内容が一時ファイルに書かれます。エディターのバックアップやスワップの保存先に注意してください。

## 起動

```sh
make credentials-run                    # serve
make credentials-run ARGS='db up'       # migration
make credentials-run ARGS='db status'
```

ビルド後、復号した値を環境変数として渡し、`production` 環境で実行します。平文のファイルは作りません。
本番サーバーでの秘密鍵の渡し方は [issue #6](https://github.com/Syati/go-todo/issues/6) で決めます。

## 鍵の交換

1. 新しい鍵を別のファイルに作り、パスワードマネージャーに控えます。

   ```sh
   mise exec -- age-keygen -o ~/.config/sops/age/keys-new.txt
   ```

2. `.sops.yaml` の公開鍵を新しいものに置き換えます。
3. 受信者とデータキーを交換します。途中で新旧両方の鍵を使うので、一時的に 1 つのファイルにまとめます。

   ```sh
   cd ~/.config/sops/age
   (umask 077; cat keys.txt keys-new.txt > keys-both.txt)
   cd -
   SOPS_AGE_KEY_FILE=~/.config/sops/age/keys-both.txt make credentials-rotate
   ```

4. 新しい鍵だけで起動できることを確認し、`keys-new.txt` を `keys.txt` に置き換えて `keys-both.txt` を消します。

   ```sh
   SOPS_AGE_KEY_FILE=~/.config/sops/age/keys-new.txt make credentials-run ARGS='db status'
   ```

**鍵が漏れた場合は、DB のパスワードなど中身の値も変更してください。** 過去のコミットは古い鍵で復号できるままです。
