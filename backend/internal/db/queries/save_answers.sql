-- name: InsertQuestionAnswer :exec
-- 問い1つの答えを入れる。同じ利用者と問いの組みの行がもうあれば、何も入れず、エラーにもしない。
-- 読み終えた日時は、列の既定値（now()）で入る。同じトランザクションの中では、どの行も同じ日時になる。
INSERT INTO question_answers(
      user_id
    , question_id
    , answer
    , gave_up
) VALUES (
      @user_id
    , @question_id
    , @answer
    , @gave_up
) ON CONFLICT (user_id, question_id) DO NOTHING;
