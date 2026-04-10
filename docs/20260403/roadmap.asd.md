- src/
	- client/
		- adapters/
			- cli/ (input)
				- platform/
					- go.mod
					- main.go
					- bootstrap.go

			- eventchannel/ (input|output)
				- supabase/
					- go.mod
					- consumer.go
					- publisher.go
					- mapper.go

			- apiservice/ (output)
				- platform/
					- go.mod
					- client.go
					- mapper.go

			- resolutionengine/ (output)
				- mock/
					- go.mod
					- engine.go
				- hatsu1101/
					- go.mod
					- engine.go
				- hatsu1102/
					- go.mod
					- engine.go
				- muttsu1101/
					- go.mod
					- engine.go

			- workspace/ (output)
				- git/
					- go.mod
					- workspace.go
					- mapper.go

			- toolprovider/ (output)
				- brave/
					- go.mod
					- provider.go
				- duckduckgo/
					- go.mod
					- provider.go
				- mcpbeta/
					- go.mod
					- provider.go
				- multirepo/
					- go.mod
					- provider.go
				- composite/
					- go.mod
					- provider.go
				- platform/
					- fs/
						- go.mod
						- provider.go
					- git/
						- go.mod
						- provider.go
					- shell/
						- go.mod
						- provider.go
					- web/
						- go.mod
						- provider.go

		- source/
			- application/
				- usecases/
					- runagentloopusecase/
						- command.go
						- handler.go
						- response.go
					- resolvetaskusecase/
						- command.go
						- handler.go
						- response.go
					- executetoolusecase/
						- command.go
						- handler.go
						- response.go

				- services/
					- contextmanager/
						- manager.go
						- estimator.go
					- toolrouter/
						- router.go
					- orchestration/
						- dispatcher.go
						- planner.go
					- compactation/
						- service.go

				- workers/
					- eventworker.go
					- loopworker.go

				- go.mod

			- domain/
				- agent/
				- job/
				- tool/
				- workspace/
				- resolution/

			- ports/
				- input/
					- runagentloop.go
					- resolvetask.go
					- executetool.go

				- output/
					- apiservice.go
					- resolutionengine.go
					- eventchannel.go
					- workspace.go
					- toolprovider.go

		- presentation/
			- naoki/
				- main.go
				- bootstrap.go

	- service/
		- adapters/
			- httpapi/ (input)
				- platform/
					- go.mod
					- router.go
					- middleware.go
					- server.go

			- eventchannel/ (input|output)
				- supabase/
					- go.mod
					- consumer.go
					- publisher.go
					- mapper.go

			- llmclient/ (output)
				- mock/
					- go.mod
					- client.go
				- anthropic/
					- go.mod
					- client.go
					- mapper.go
				- deepseek/
					- go.mod
					- client.go
					- mapper.go
				- openai/
					- go.mod
					- client.go
					- mapper.go

			- issuetracker/ (output)
				- mock/
					- go.mod
					- tracker.go
				- supabase/ (platform)
					- go.mod
					- tracker.go
					- mapper.go
				- jira/
					- go.mod
					- tracker.go
					- mapper.go
				- notion/
					- go.mod
					- tracker.go
					- mapper.go
				- linear/
					- go.mod
					- tracker.go
					- mapper.go
				- github/
					- go.mod
					- tracker.go
					- mapper.go

			- issuestore/ (output)
				- sqlite/
					- go.mod
					- store.go
					- mapper.go

			- projectregistry/ (output)
				- sqlite/
					- go.mod
					- registry.go
					- mapper.go

			- schemastore/ (output)
				- sqlite/
					- go.mod
					- store.go
					- mapper.go

			- jobqueue/ (output)
				- mock/
					- go.mod
					- queue.go
				- sqlite/
					- go.mod
					- repository.go
					- locker.go
					- checkpoint.go
					- mapper.go

			- authprovider/ (output)
				- mock/
					- go.mod
					- provider.go
				- static/
					- go.mod
					- provider.go

		- source/
			- application/
				- usecases/
					- createissueusecase/
						- command.go
						- handler.go
						- response.go
					- updateissueusecase/
						- command.go
						- handler.go
						- response.go
					- getprojectcontextusecase/
						- command.go
						- handler.go
						- response.go
					- enqueuejobusecase/
						- command.go
						- handler.go
						- response.go
					- processllmrequestusecase/
						- command.go
						- handler.go
						- response.go

				- services/
					- orchestration/
						- dispatcher.go
					- auth/
						- service.go

				- workers/
					- jobworker.go
					- syncworker.go

				- go.mod

			- domain/
				- issue/
				- project/
				- tracker/
				- schema/
				- job/
				- auth/

			- ports/
				- input/
					- createissue.go
					- updateissue.go
					- getprojectcontext.go
					- enqueuejob.go
					- processllmrequest.go

				- output/
					- llmclient.go
					- issuetracker.go
					- issuestore.go
					- projectregistry.go
					- schemastore.go
					- jobqueue.go
					- eventchannel.go
					- authprovider.go

		- presentation/
			- api/
				- main.go
				- bootstrap.go