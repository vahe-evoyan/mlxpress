# Run your first model with MLXpress

The recordings follow `mlx-community/Qwen3-0.6B-4bit` from setup to a working chat and tool call. Each clip shows the MLXpress window in a terminal-mac guest running macOS 27.3.1 with 4 GiB of memory.

| Watch | What to look for |
| --- | --- |
| [First launch · 18 s](media/setup.mp4) | Install MLX-LM and check Metal availability. |
| [Find, stop and resume · 29 s](media/journey.mp4) | Inspect the model, interrupt a pull, resume from Library and watch the automatic test. Played at 2× speed. |
| [Registration and testing · 14 s](media/library.mp4) | Toggle OpenCode registration, run Test and inspect Server. Played at 1.33× speed. |

## Set up the runtime

Install the Homebrew cask, launch MLXpress and select **Set Up MLXpress**. The app uses uv to install the released MLX-LM package and checks GPU availability. Select **Get Started** when installation completes. If you close the window, use the M in the menu bar to open it again.

![Setup completed with MLX-LM 0.32.2 and Metal available](media/setup.png)

## Pick a model

Open **Discover**, enter `Qwen3-0.6B-4bit`, press Return and select the result published by `mlx-community`. Check architecture support and how much memory the weights occupy before choosing **Download**. Allow extra memory for the context and other apps.

![Discover showing the 351 MB Qwen3 model, compatibility and memory fit](media/discover.png)

## Stop and resume

Choose **Stop Download** to keep partial files. Open **Library** and wait for the **Incomplete** badge. Use the row’s **…** menu and select **Resume Download**. Registration and testing become available once the weights are complete.

![An interrupted pull with 16 MB cached and the Incomplete badge](media/resume.png)

## Start the server and test the model

On a fresh Mac, open **Library → … → Set as Server Default** after the first download. This creates the launch agent and starts the server. Wait for **Server running**, then choose **Test**. If the automatic test ran before the server started, repeat just the test.

The standard endpoint is `http://127.0.0.1:8090/v1`. The recordings use a separate MLX-LM process on port 18090 so the guest’s existing service can keep running. The server was already available when the recorded download completed.

![Server pane showing the isolated MLX-LM endpoint, memory, disk and model cache](media/server.png)

**Chat** checks for a usable reply. **Tool calls** checks whether the model requests the weather function. **Reasoning** indicates that the response included a separate reasoning field. Switch **Available in OpenCode** off to unregister a model while keeping the files. Switch it back on and restart OpenCode to refresh its model picker.

![Library showing OpenCode registration and successful chat and tool-call checks](media/library.png)

## Check the same workflow in Terminal

```sh
repo=mlx-community/Qwen3-0.6B-4bit
mlxpress setup --check
mlxpress search Qwen3-0.6B-4bit
mlxpress info "$repo"
mlxpress pull "$repo"
mlxpress list --json
mlxpress status
# On a fresh installation, set the default once to start the server.
mlxpress set-default "$repo"
mlxpress test "$repo" --json
```

The VM run used an isolated config and cache. The CLI reported 351,386,061 bytes, a complete model and a matching OpenCode entry. The live test returned `ready` with both `chat_ok` and `tool_ok` true. After stopping the temporary server, the CLI reported that the server was unavailable. Deleting the test model cleared its registration and returned the library to an empty list.
