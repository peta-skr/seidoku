-- name: LockLLMCalls :exec
-- 数えてから入れるまでのあいだ、ほかの人が割り込めないようにする。トランザクションが終わると、ひとりでに外れる。
-- これがないと、残り1回のときに同時に来た2人が、どちらも「あと1回ある」と読んで、上限を超える。
-- 読むだけの処理は待たせない。
LOCK TABLE llm_calls IN SHARE ROW EXCLUSIVE MODE;

-- name: CountLLMCalls :one
-- LLM を呼んだ回数を、2つまとめて数える。今日その利用者が呼んだ分と、今月に全員が呼んだ分。
-- 今日と今月の始まりは、Go から渡す。日本時間で区切るのと、テストで時計を差し替えられるようにするため。
SELECT
      count(*) FILTER (WHERE user_id = @user_id::uuid AND called_at >= @day_start::timestamptz) AS user_today
    , count(*) AS everyone_this_month
FROM
    llm_calls
WHERE
    called_at >= @month_start::timestamptz
;

-- name: InsertLLMCall :exec
-- LLM を呼んだ記録を1行入れる。
INSERT INTO llm_calls(
      user_id
    , called_at
) VALUES (
      @user_id
    , @called_at
);
